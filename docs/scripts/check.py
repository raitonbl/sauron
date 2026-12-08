#!/usr/bin/env python3
"""The docs checker: rules R1 to R22 of the plan, over content/, data/glossary.toml, config.toml, diagrams/, the skill of skill/ and the links the READMEs, the rule files and the skill make into the site (never the build output).

Prints "R<n> <file>: <message>" per violation and exits 1 on any; --list-ids prints every defined ID.
Python 3.11+, standard library only.
"""

from __future__ import annotations

import argparse
import datetime
import html
import json
import posixpath
import re
import sys
import tomllib
import zipfile
from collections.abc import Callable, Iterator
from dataclasses import dataclass, field
from pathlib import Path
from urllib.parse import unquote

import skill

ROOT = Path(__file__).resolve().parent.parent  # docs/

KINDS = ("concept", "task", "tutorial", "reference", "requirement", "feature", "view", "adr", "threat", "control")
# the kinds whose page holds 1+ records: [[extra.records]]
RECORD_KINDS = ("requirement", "feature", "adr", "threat", "control")
AUDIENCES = ("non-technical", "product-manager", "product-owner", "operator", "developer", "plugin-author", "security")
LISTINGS = ("requirements", "threats")
VIEWS = ("c1", "c2", "c3", "sequence", "state", "dfd")
TOP_KEYS = ("title", "description", "weight", "draft", "sort_by", "template", "page_template", "extra")
# the keys of a card section, a section _index.md with no body (R13); a collection root also has page_template
CARD_KEYS = ("title", "description", "weight", "sort_by", "template")
SECTION_TEMPLATE, COLLECTION_PAGE_TEMPLATE = "docs.html", "doc-page.html"
# the only keys of the root _index.md (R13); its extra holds extra.devlab.home alone
ROOT_KEYS = ("title", "description", "sort_by", "extra")
CARD_DESCRIPTION = (20, 240)
ADR_HEADINGS = ("Context", "Decision", "Alternatives considered", "Consequences")
MIN_BODY_WORDS = 20
SOURCE_EXTENSIONS = "go|proto|mod|puml|py|scss|html|toml|yaml|yml|json|md"
# the only links into the repository a page keeps (R15): the plugin contract's .proto files and Reporting's advisory form
CONTRACT_PAGE, CONTRACT_SUFFIX = "reference/plugin-contract.md", ".proto"
ADVISORY_PAGE, ADVISORY_PATH = "specification/security/reporting.md", "security/advisories/"
# the pages of content/ where code may be quoted and Go files named (R12, R15)
CODE_PAGES = ("tutorials/build-a-plugin.md", "reference/plugin-sdk.md", CONTRACT_PAGE)
# a page names none of them (R15): the new names only as file names, in capitals
REPOSITORY_FILES = re.compile(r"(?i:README|CONSTITUTION)|\b(?:ARCHITECTURE|DECISIONS|AGENTS)\.md\b")
# what renders as nothing between two letters: a tag, a comment, a soft hyphen or a zero-width character (R15)
INVISIBLE = re.compile(r"<!--.*?-->|<[^<>\n]*>|[\u00ad\u200b-\u200d\u2060\ufeff]")
GO_FILE = re.compile(r"\b[A-Za-z0-9_]+\.go\b")
TEST_FUNCTION = re.compile(r"\bTest[A-Z][A-Za-z0-9_]*")
MAX_VIEW_ELEMENTS = 13

QUALITY_ATTRIBUTES = ("SEC", "OBS", "REL", "PRF", "MNT")
CONSTRAINTS = ("PRT", "SUP")
# ID scheme -> (kind of the page, digits of the number)
SCHEMES = {
    "REQ-F": ("requirement", 3),
    "FEAT": ("feature", 2),
    "ADR": ("adr", 4),
    "THR": ("threat", 3),
    "CTL": ("control", 3),
    **{f"NFR-{q}": ("requirement", 3) for q in (*QUALITY_ATTRIBUTES, *CONSTRAINTS)},
}
RECORD_ID = re.compile(rf"^({'|'.join(SCHEMES)})-(\d+)$")
REQUIREMENT_SCHEMES = "|".join(scheme for scheme, (kind, _) in SCHEMES.items() if kind == "requirement")
# <requirement ID>.<n>: group 1 is the requirement's ID, group 2 the number
CRITERION_ID = re.compile(rf"^((?:{REQUIREMENT_SCHEMES})-\d+)\.(\d+)$")
CRITERION_KEYS = ("id", "given", "when", "then")
# the page that defines the records of a scheme (R2); an ADR's page is worked out below
RECORD_PAGES = {
    "REQ-F": "specification/requirements/functional.md",
    "FEAT": "specification/features.md",
    "THR": "specification/security/threats.md",
    "CTL": "specification/security/controls.md",
    **{f"NFR-{q}": "specification/requirements/quality-attributes.md" for q in QUALITY_ATTRIBUTES},
    **{f"NFR-{q}": "specification/requirements/constraints.md" for q in CONSTRAINTS},
}
# an ADR is on the Decisions section or on a page under it, one per container (A1)
ADR_PAGE = re.compile(r"specification/decisions/_index\.md|specification/decisions/([a-z0-9-]+)\.md")
NAME = r"[a-z0-9]+(?:\.[a-z0-9]+)*"
ELEMENT_ID = re.compile(rf"^(?:ctx|ctr|cmp\.(?:run|int|host|sdk))\.{NAME}$")
# the page that defines an element, by the prefix of its ID
ELEMENT_FILES = {
    "ctx": "concepts/architecture/system-context.md",
    "ctr": "concepts/architecture/containers.md",
    "cmp.run": "concepts/architecture/sauron-cli/running-a-project.md",
    "cmp.int": "concepts/architecture/sauron-cli/executing-a-step.md",
    "cmp.host": "concepts/architecture/sauron-cli/hosting-plugins.md",
    "cmp.sdk": "concepts/architecture/sauron-plugin/serving-a-plugin-call.md",
}
# the files (glob patterns) whose links into the site R18 resolves, relative to the repository root
SITE_LINKERS = (
    "README.md", "cli/README.md", "plugin-sdk/README.md", "integration-test/README.md",
    "CONSTITUTION.md", "cli/CONSTITUTION.md", "plugin-sdk/CONSTITUTION.md", "integration-test/CONSTITUTION.md",
    "AGENTS.md", "docs/README.md", "docs/CONSTITUTION.md", "ARCHITECTURE.md", "DECISIONS.md", "docs/adr/*.md",
    "docs/skill/*/SKILL.md", "docs/skill/*/references/*.md",
)

# the glossary's terms, data the glossary and term components render (R1, R11, R15)
GLOSSARY = "data/glossary.toml"
TERM_ID = re.compile(r"^[a-z0-9-]+$")
TERM_KEYS = ("id", "term", "short", "page")
FRONT = re.compile(r"\A\+\+\+\r?\n(.*?)\r?\n\+\+\+[ \t]*(?:\r?\n(.*))?\Z", re.S)
REF_CALL = re.compile(r"""<ref\s+id\s*=\s*["']([^"']+)["']""")
DIAGRAM_CALL = re.compile(r"""<diagram\s+src\s*=\s*["']([^"']+)["']""")
# the Takeaways callout: the block from its opening tag to its closing tag, the bullets in group 1
TAKEAWAYS = re.compile(
    r"""(?s)\{%-?\s*<devlab\.callout\s+type\s*=\s*["']tip["']\s+title\s*=\s*["']Takeaways["']\s*>\s*-?%\}(.*?)\{%-?\s*</devlab\.callout>\s*-?%\}"""
)
BULLET = re.compile(r"(?m)^[ \t]*(?:[-*+]|\d+[.)])[ \t]")
MAX_TAKEAWAYS = 3
# the calls of the components DevLab's replace: refused (R11)
GONE_CALL = re.compile(r"\{%-?\s*</?(?:deep|takeaways|callout)\b")
PLACEHOLDER = re.compile(r"\b(?:TODO|TBD)\b|\b[Ll]orem\b")
# fenced blocks and inline code quote identifiers (context.TODO), so R11 skips them
CODE = re.compile(r"(?ms)^[ \t]*(```|~~~).*?^[ \t]*\1|`[^`\n]*`")
# a Markdown link or image target that has no scheme and is not a Zola @/ link or an anchor
RELATIVE_LINK = re.compile(r"\]\((?![a-zA-Z][a-zA-Z0-9+.-]*:|@/|#)([^)\s]+)")
# the same target in a reference definition ([n]: target; a footnote [^n]: is none) and in an HTML <a href>
REFERENCE_LINK = re.compile(r"(?m)^[ ]{0,3}\[(?!\^)[^\]\n]+\]:[ \t]*<?(?![a-zA-Z][a-zA-Z0-9+.-]*:|@/|#)([^\s>]+)")
HTML_LINK = re.compile(r"""<a\b[^>]*?\bhref\s*=\s*["']?(?![a-zA-Z][a-zA-Z0-9+.-]*:|@/|#)([^"'\s>]+)""", re.I)
ELEMENT_MACRO = re.compile(
    r"^\s*(?:Person|System|Container|Component)(?:Db|Queue)?(?:_Ext)?\(\s*([A-Za-z0-9_]+)", re.M
)
REL_MACRO = re.compile(r"^\s*(?:Bi)?Rel[A-Za-z_]*\(\s*([A-Za-z0-9_]+)\s*,\s*([A-Za-z0-9_]+)", re.M)
PROCEDURE_CALL = re.compile(r"\$([A-Za-z0-9_]+)\(")
NOT_VIEWS = ("model", "style")


@dataclass
class Page:
    file: str  # relative to docs/
    path: str  # relative to content/
    fm: dict = field(default_factory=dict)
    body: str = ""
    error: str = ""

    @property
    def is_index(self) -> bool:
        return self.path.endswith("_index.md")

    @property
    def is_root(self) -> bool:
        return self.path == "_index.md"

    @property
    def is_section(self) -> bool:
        """A section _index.md below the root."""
        return self.is_index and not self.is_root

    @property
    def has_body(self) -> bool:
        return bool(self.body.strip())

    @property
    def is_card(self) -> bool:
        """A section with no body: DevLab draws its title, its description and one card per child."""
        return self.is_section and not self.has_body

    @property
    def is_page(self) -> bool:
        """A page of the site: a page, or a section with a body. The root and the card sections are no page."""
        return not self.is_index or (self.is_section and self.has_body)

    @property
    def extra(self) -> dict:
        extra = self.fm.get("extra")
        return extra if isinstance(extra, dict) else {}

    @property
    def kind(self) -> str:
        kind = self.extra.get("kind")
        return kind if isinstance(kind, str) else ""

    @property
    def records(self) -> list[dict]:
        """The [[extra.records]] tables of the page."""
        records = self.extra.get("records")
        return [r for r in records if isinstance(r, dict)] if isinstance(records, list) else []

    def text_fields(self) -> list[str]:
        """The title, the lead, the body and the strings of the records (the sentences of their criteria included)."""
        strings = [s for r in self.records for s in record_strings(r)]
        return [v for v in (self.fm.get("title"), self.fm.get("description"), self.body) if isinstance(v, str)] + strings


def criteria_of(record: dict) -> list[dict]:
    criteria = record.get("criteria")
    return [c for c in criteria if isinstance(c, dict)] if isinstance(criteria, list) else []


# keys of a record that hold IDs, paths or a date, not text a reader reads
NOT_TEXT = ("id", "date", "elements", "requirements", "threats")


def record_strings(record: dict) -> Iterator[str]:
    for key, value in record.items():
        if key not in NOT_TEXT:
            yield from front_matter_strings(value)


@dataclass
class Site:
    root: Path
    pages: list[Page]
    model: str | None  # diagrams/model.puml, comments stripped
    views: dict[str, str]  # diagrams/<view>.puml by name, comments stripped
    repository: str  # [extra] github of config.toml
    base_url: str = ""  # base_url of config.toml, the address of the site
    footer_note: str | None = None  # [extra.devlab.footer] note of config.toml
    configured: bool = False  # config.toml exists
    collections: dict[str, object] = field(default_factory=dict)  # [extra.devlab.collections] of config.toml
    navigation: list[object] = field(default_factory=list)  # [extra.devlab.navigation] links of config.toml
    svgs: list[str] = field(default_factory=list)  # static/diagrams/*.svg by name
    static_dirs: set[str] = field(default_factory=set)  # the top-level directories of static/
    glossary: object = None  # data/glossary.toml, parsed; None when the file does not exist
    glossary_error: str = ""  # why data/glossary.toml could not be parsed

    @property
    def repo_root(self) -> Path:
        return self.root.parent

    def by_kind(self, kind: str) -> list[Page]:
        return [p for p in self.pages if p.kind == kind and p.is_page]


Finding = tuple[str, str]  # file, message


def strip_puml(text: str) -> str:
    return re.sub(r"(?m)^\s*'.*$", "", re.sub(r"(?s)/'.*?'/", "", text))


def load(root: Path) -> Site:
    pages = []
    content = root / "content"
    for md in sorted(content.rglob("*.md")):
        page = Page(file=md.relative_to(root).as_posix(), path=md.relative_to(content).as_posix())
        match = FRONT.match(md.read_text(encoding="utf-8"))
        if not match:
            page.error = "no front matter between +++ lines"
        else:
            try:
                page.fm = tomllib.loads(match.group(1))
            except tomllib.TOMLDecodeError as e:
                page.error = f"front matter is not valid TOML: {e}"
            page.body = match.group(2) or ""
        pages.append(page)
    diagrams = root / "diagrams"
    model = diagrams / "model.puml"
    config = root / "config.toml"
    settings = tomllib.loads(config.read_text(encoding="utf-8")) if config.is_file() else {}
    extra = settings.get("extra", {})
    devlab = extra.get("devlab", {})
    repository = str(extra.get("github", ""))
    note = devlab.get("footer", {}).get("note")
    collections = devlab.get("collections", {})
    links = devlab.get("navigation", {}).get("links", [])
    static = root / "static"
    glossary, glossary_error = None, ""
    if (terms := root / GLOSSARY).is_file():
        try:
            glossary = tomllib.loads(terms.read_text(encoding="utf-8"))
        except tomllib.TOMLDecodeError as e:
            glossary_error = f"not valid TOML: {e}"
    return Site(
        root=root,
        pages=pages,
        model=strip_puml(model.read_text(encoding="utf-8")) if model.is_file() else None,
        views={
            p.stem: strip_puml(p.read_text(encoding="utf-8"))
            for p in sorted(diagrams.glob("*.puml"))
            if p.stem not in NOT_VIEWS
        },
        repository=repository.rstrip("/"),
        base_url=str(settings.get("base_url", "")).rstrip("/"),
        footer_note=str(note) if note is not None else None,
        configured=config.is_file(),
        collections=collections if isinstance(collections, dict) else {},
        navigation=links if isinstance(links, list) else [],
        svgs=sorted(p.stem for p in (static / "diagrams").glob("*.svg")),
        static_dirs={p.name for p in static.iterdir() if p.is_dir()} if static.is_dir() else set(),
        glossary=glossary,
        glossary_error=glossary_error,
    )


def alias(element_id: str) -> str:
    return element_id.replace(".", "_")


def as_list(value: object) -> list[str]:
    """The strings of a value that is a string or a list of strings."""
    return [value] if isinstance(value, str) else [v for v in value if isinstance(v, str)] if isinstance(value, list) else []


def elements_of(page: Page) -> list[dict]:
    if page.kind != "view":
        return []
    elements = page.extra.get("elements")
    return [e for e in elements if isinstance(e, dict)] if isinstance(elements, list) else []


def record_pairs(pages: list[Page]) -> Iterator[tuple[Page, dict]]:
    """Every (page, record) of the pages."""
    for p in pages:
        for record in p.records:
            yield p, record


def defined_ids(site: Site) -> list[tuple[str, str]]:
    """Every (ID, file) a page defines: records (the features included) by [[extra.records]], their criteria by
    [[extra.records.criteria]], elements by the view page's tables."""
    found = []
    for p in site.pages:
        if not p.is_page:
            continue
        for record in p.records:
            if isinstance(record.get("id"), str):
                found.append((record["id"], p.file))
            found += [(c["id"], p.file) for c in criteria_of(record) if isinstance(c.get("id"), str)]
        found += [(e["id"], p.file) for e in elements_of(p) if isinstance(e.get("id"), str)]
    return found


# --- headings and the sections of a body ---------------------------------------------------------


@dataclass
class Section:
    title: str
    id: str | None  # the explicit {#id} of the heading
    text: str  # up to the next heading of the same level


def heading_parts(raw: str) -> tuple[str, str | None]:
    """The title and the explicit {#id} of a heading's text."""
    raw = re.sub(r"[ \t]+#+$", "", raw.strip())
    if match := re.search(r"[ \t]*\{#([^}\s]+)\}$", raw):
        return raw[: match.start()].strip(), match.group(1)
    return raw, None


def headed_sections(body: str, level: int) -> list[Section]:
    """The sections of a body at one heading level, in order; fenced blocks hold no heading."""
    found: list[tuple[str, str | None, list[str]]] = []
    fenced = False
    for line in body.splitlines():
        if line.lstrip().startswith(("```", "~~~")):
            fenced = not fenced
        elif not fenced and (match := re.match(rf"#{{{level}}}(?!#)[ \t]+(.*)$", line)):
            found.append((*heading_parts(match.group(1)), []))
            continue
        if found:
            found[-1][2].append(line)
    return [Section(title, ident, "\n".join(lines).strip()) for title, ident, lines in found]


HTML_ANCHOR = re.compile(r"""<a\s+id\s*=\s*["']([^"']+)["']""")


def heading_ids(body: str) -> set[str]:
    """The explicit id of a body: the {#id} of every heading, at any level, and an inline <a id="..."></a>."""
    found, fenced = set(), False
    for line in body.splitlines():
        if line.lstrip().startswith(("```", "~~~")):
            fenced = not fenced
        elif not fenced and (match := re.match(r"#{1,6}[ \t]+(.*)$", line)):
            if ident := heading_parts(match.group(1))[1]:
                found.add(ident)
        elif not fenced:
            found.update(HTML_ANCHOR.findall(line))
    return found


def page_anchors(p: Page) -> set[str]:
    """What a link may name on a page: a heading's explicit id, a record's ID in lower case, a criterion's or an
    element's ID."""
    found = heading_ids(p.body)
    for record in p.records:
        if isinstance(record.get("id"), str):
            found.add(record["id"].lower())
        found.update(c["id"] for c in criteria_of(record) if isinstance(c.get("id"), str))
    found.update(e["id"] for e in elements_of(p) if isinstance(e.get("id"), str))
    return found


# --- R1: front matter, and the glossary's terms -----------------------------------------------------


def one_of(*values: str) -> Callable[[object], str | None]:
    return lambda v: None if v in values else f"must be one of {', '.join(values)}"


def text(v: object) -> str | None:
    return None if isinstance(v, str) and v.strip() else "must be a non-empty string"


def flag(v: object) -> str | None:
    return None if isinstance(v, bool) else "must be true or false"


def anything(v: object) -> str | None:
    return None


def string_list(v: object) -> str | None:
    ok = isinstance(v, list) and all(isinstance(i, str) for i in v)
    return None if ok else "must be a list of criterion IDs"


def ids(v: object) -> str | None:
    ok = isinstance(v, list) and all(isinstance(i, str) for i in v)
    return None if ok else "must be a list of IDs"


def ids_1(v: object) -> str | None:
    return ids(v) or (None if v else "needs 1+ IDs")


def stride(v: object) -> str | None:
    letters = [v] if isinstance(v, str) else v
    ok = isinstance(letters, list) and letters and all(i in tuple("STRIDE") for i in letters)
    return None if ok else "must be S, T, R, I, D or E, or a list of them"


# kind -> (required extra keys, optional extra keys) of the page, each with a validator. A record page's keys are
# the records' (RECORD_SPECS).
SPECS: dict[str, tuple[dict, dict]] = {
    "concept": ({}, {}),
    "task": ({}, {}),
    "tutorial": ({}, {}),
    "reference": ({}, {}),
    "requirement": ({}, {}),
    "feature": ({}, {}),
    "view": ({"view": one_of(*VIEWS), "diagram": text}, {"elements": anything}),
    "adr": ({}, {}),
    "threat": ({}, {}),
    "control": ({}, {}),
}
# kind of a record page -> (required keys, optional keys) of each of its records. The ADR keys status and date are
# validated by R5, which owns them.
RECORD_SPECS: dict[str, tuple[dict, dict]] = {
    "requirement": (
        {
            "id": text,
            "area": text,
            "priority": one_of("must", "should", "could", "unset"),
            "criteria": anything,  # R16 owns the criteria
        },
        {},
    ),
    "feature": ({"id": text, "requirements": ids_1, "elements": ids_1}, {"acceptance": string_list}),  # R3 resolves them
    "adr": (
        {"id": text, "elements": ids_1},
        {"status": anything, "date": anything, "requirements": ids},
    ),
    "threat": (
        {
            "id": text,
            "boundary": one_of("TB-1", "TB-2", "TB-3", "TB-4", "TB-5"),
            "stride": stride,
            "status": one_of("mitigated", "partially-mitigated", "accepted-gap"),
            "elements": ids_1,
        },
        {"likelihood": one_of("low", "medium", "high"), "impact": one_of("low", "medium", "high")},
    ),
    "control": (
        {"id": text, "status": one_of("implemented", "partial"), "threats": ids_1, "elements": ids_1},
        {"requirements": ids},
    ),
}
ELEMENT_REQUIRED = ("id", "name", "type", "role")
ELEMENT_OPTIONAL = ("details", "page")
# keys an element no longer has, with what replaces them
ELEMENT_REFUSED = {
    "does": "it is 'role' now",
    "technology": "the technology is the first words of 'details'",
    "source": "state it on the page; an element links only its 'page'",
}
# keys a record no longer has, with what replaces them
RECORD_REFUSED = {
    "rules": "the record states the rule it sets in its own text",
}


def r1(site: Site) -> Iterator[Finding]:
    for p in site.pages:
        if p.error:
            yield p.file, p.error
            continue
        yield from front_matter(site, p)
    yield from glossary_terms(site)


def terms_of(site: Site) -> list[dict]:
    terms = site.glossary.get("terms") if isinstance(site.glossary, dict) else None
    return [t for t in terms if isinstance(t, dict)] if isinstance(terms, list) else []


def glossary_terms(site: Site) -> Iterator[Finding]:
    """Each [[terms]] table of data/glossary.toml has a unique id ([a-z0-9-]+), a term and a short, and only an optional
    page besides: an @/ path that names a page of content/, its #anchor an explicit id of that page."""
    if site.glossary_error:
        yield GLOSSARY, site.glossary_error
        return
    if site.glossary is None:
        return
    terms = site.glossary.get("terms")
    if set(site.glossary) != {"terms"} or not isinstance(terms, list) or not all(isinstance(t, dict) for t in terms):
        yield GLOSSARY, "terms must be a list of [[terms]] tables, and the file holds nothing else"
        return
    pages = {p.path: p for p in site.pages}
    seen = set()
    for n, t in enumerate(terms, start=1):
        ident = t.get("id")
        if not (isinstance(ident, str) and TERM_ID.match(ident)):
            yield GLOSSARY, f"term {n}: id must match [a-z0-9-]+"
            name = f"term {n}"
        else:
            name = f"term '{ident}'"
            if ident in seen:
                yield GLOSSARY, f"term id '{ident}' is defined twice"
            seen.add(ident)
        for key in t:
            if key not in TERM_KEYS:
                yield GLOSSARY, f"{name}: unknown key '{key}'"
        for key in ("term", "short"):
            if text(t.get(key)):
                yield GLOSSARY, f"{name}: {key} must be a non-empty string"
        if "page" not in t:
            continue
        page = t["page"]
        if not (isinstance(page, str) and page.startswith("@/")):
            yield GLOSSARY, f"{name}: page must be an @/ path to a page of content/"
            continue
        path, _, anchor = page.removeprefix("@/").partition("#")
        target = pages.get(path)
        if target is None:
            yield GLOSSARY, f"{name}: page {page} names no page"
        elif anchor and anchor not in page_anchors(target):
            yield GLOSSARY, f"{name}: page {path} has no anchor #{anchor} (an explicit id)"


def glossary_strings(site: Site) -> list[str]:
    """The text a reader sees of each term: its term and its short."""
    return [v for t in terms_of(site) for v in (t.get("term"), t.get("short")) if isinstance(v, str)]


def front_matter(site: Site, p: Page) -> Iterator[Finding]:
    fm, f = p.fm, p.file
    if p.is_root:
        yield from root_front_matter(p)
        return  # R13 owns the rest of the root _index.md
    if p.is_card:
        if text(fm.get("title")):
            yield f, "title must be a non-empty string"
        if "weight" in fm and (not isinstance(fm["weight"], int) or isinstance(fm["weight"], bool)):
            yield f, "weight must be an integer"
        return  # R13 owns the keys of a card section
    for key in fm:
        if key == "taxonomies":
            yield f, "[taxonomies] is refused: a link is a key of a record"
        elif key not in TOP_KEYS:
            yield f, f"unknown front matter key '{key}'"
    if text(fm.get("title")):
        yield f, "title must be a non-empty string"
    description = fm.get("description")
    if description is not None and not (isinstance(description, str) and 20 <= len(description) <= 240):
        yield f, "description (the lead) must be 20 to 240 characters"
    weight = fm.get("weight")
    if "weight" in fm and (not isinstance(weight, int) or isinstance(weight, bool)):
        yield f, "weight must be an integer"
    if "weight" not in fm and not p.is_index:
        yield f, "weight is required"
    if "draft" in fm and flag(fm["draft"]):
        yield f, f"draft {flag(fm['draft'])}"
    if p.is_index:
        if "sort_by" in fm and fm["sort_by"] != "weight":
            yield f, "sort_by must be \"weight\""
        for key in ("template", "page_template"):
            if key in fm and text(fm[key]):
                yield f, f"{key} must be a non-empty string"
    else:
        for key in ("sort_by", "template", "page_template"):
            if key in fm:
                yield f, f"{key} is only allowed in a section _index.md"
    if not isinstance(fm.get("extra"), dict):
        yield f, "[extra] table is required"
        return
    extra = p.extra
    audience = extra.get("audience")
    if audience is not None and not (
        isinstance(audience, list) and all(a in AUDIENCES for a in audience)
    ):
        yield f, f"audience must be a list of: {', '.join(AUDIENCES)}"
    kind = extra.get("kind")
    if kind not in KINDS:
        yield f, f"kind must be one of {', '.join(KINDS)}"
        return
    required, optional = SPECS[kind]
    allowed = {"kind", "audience", *required, *optional}
    if kind in RECORD_KINDS:
        allowed.add("records")
    if kind in ("concept", "reference"):
        allowed.add("listing")
        if "listing" in extra and extra["listing"] not in LISTINGS:
            yield f, f"listing must be one of {', '.join(LISTINGS)}"
    for key in extra:
        if key not in allowed:
            yield f, f"unknown extra key '{key}' for kind {kind}"
    for key, check in {**required, **optional}.items():
        if key not in extra:
            if key in required:
                yield f, f"extra.{key} is required for kind {kind}"
        elif (problem := check(extra[key])) is not None:
            yield f, f"extra.{key} {problem}"
    if kind in RECORD_KINDS:
        yield from record_tables(p, kind)
    if kind == "view":
        yield from view_elements(site, p)


def root_front_matter(p: Page) -> Iterator[Finding]:
    """The root _index.md: its title, its lead and sort_by; R13 owns its other keys."""
    fm, f = p.fm, p.file
    if text(fm.get("title")):
        yield f, "title must be a non-empty string"
    description = fm.get("description")
    if not (isinstance(description, str) and 20 <= len(description) <= 240):
        yield f, "description (the lead) must be 20 to 240 characters"
    if fm.get("sort_by") != "weight":
        yield f, "sort_by must be \"weight\""


def record_tables(p: Page, kind: str) -> Iterator[Finding]:
    records = p.extra.get("records")
    if not (isinstance(records, list) and records):
        yield p.file, f"extra.records needs 1+ [[extra.records]] tables for kind {kind}"
        return
    if not all(isinstance(r, dict) for r in records):
        yield p.file, "extra.records must be an array of tables"
        return
    required, optional = RECORD_SPECS[kind]
    for position, record in enumerate(records, start=1):
        label = record["id"] if isinstance(record.get("id"), str) and record["id"].strip() else f"#{position}"
        for key in record:
            if key in RECORD_REFUSED:
                yield p.file, f"record {label}: '{key}' is refused: {RECORD_REFUSED[key]}"
            elif key not in (*required, *optional):
                yield p.file, f"record {label}: unknown key '{key}' for kind {kind}"
        for key, check in {**required, **optional}.items():
            if key not in record:
                if key in required:
                    yield p.file, f"record {label}: '{key}' is required for kind {kind}"
            elif (problem := check(record[key])) is not None:
                yield p.file, f"record {label}: '{key}' {problem}"


def view_elements(site: Site, p: Page) -> Iterator[Finding]:
    elements = p.extra.get("elements")
    # the page an ID prefix names defines those elements; any other view only shows them
    if p.path in ELEMENT_FILES.values() and not elements:
        yield p.file, "this page defines its elements in [[extra.elements]]"
    if elements is None:
        return
    if not (isinstance(elements, list) and all(isinstance(e, dict) for e in elements)):
        yield p.file, "extra.elements must be an array of tables"
        return
    pages = {q.path: q for q in site.pages if q.is_page}
    for e in elements:
        label = e.get("id", "?")
        for key in e:
            if key in ELEMENT_REFUSED:
                yield p.file, f"element {label}: '{key}' is refused: {ELEMENT_REFUSED[key]}"
            elif key not in (*ELEMENT_REQUIRED, *ELEMENT_OPTIONAL):
                yield p.file, f"element {label}: unknown key '{key}'"
        for key in ELEMENT_REQUIRED:
            if text(e.get(key)):
                yield p.file, f"element {label}: '{key}' must be a non-empty string"
        for key in ELEMENT_OPTIONAL:
            if key in e and not isinstance(e[key], str):
                yield p.file, f"element {label}: '{key}' must be a string"
        if isinstance(e.get("page"), str):
            path, _, anchor = e["page"].partition("#")
            if path not in pages:
                yield p.file, f"element {label}: page {path} is not a page under content/"
            elif anchor and anchor not in page_anchors(pages[path]):
                yield p.file, f"element {label}: page {path} has no heading id, record, criterion or element ID {anchor}"


# --- R2: IDs -----------------------------------------------------------------------------------


@dataclass
class Home:
    kind: str  # the kind of the page that defines the ID
    where: re.Pattern[str]  # the paths under content/ that may
    hint: str  # what the finding names


def home(element_id: str) -> Home | None:
    """Where a well-formed ID is defined, or None. A criterion is defined by its requirement's page."""
    if match := CRITERION_ID.match(element_id):
        return home(match.group(1))
    if match := RECORD_ID.match(element_id):
        scheme = match.group(1)
        kind = SCHEMES[scheme][0]
        if scheme == "ADR":
            hint = "content/specification/decisions/_index.md or content/specification/decisions/<container>.md"
            return Home(kind, ADR_PAGE, hint)
        path = RECORD_PAGES[scheme]
        return Home(kind, re.compile(re.escape(path)), f"content/{path}")
    if ELEMENT_ID.match(element_id):
        parts = element_id.split(".")
        path = ELEMENT_FILES[".".join(parts[:2] if parts[0] == "cmp" else parts[:1])]
        return Home("view", re.compile(re.escape(path)), f"content/{path}")
    return None


def container_components(container: str) -> tuple[str, ...]:
    """The element ID prefixes of the components that the pages of a container define."""
    return tuple(
        f"{prefix}."
        for prefix, path in ELEMENT_FILES.items()
        if prefix.startswith("cmp.") and path.startswith(f"concepts/architecture/{container}/")
    )


def id_order(record_id: str) -> tuple[str, int] | None:
    """The order of the records on a page: by scheme, then by number (NFR-MNT before NFR-OBS)."""
    return (match.group(1), int(match.group(2))) if (match := RECORD_ID.match(record_id)) else None


def r2(site: Site) -> Iterator[Finding]:
    """IDs (criteria included) are unique, well-formed and defined where their scheme says. A gap in the numbers is
    allowed: a removed record or criterion leaves one, and an ID is never reused. A record page's sections are its
    records; so is a feature's."""
    pages = {p.file: p for p in site.pages}
    seen: dict[str, str] = {}
    for element_id, file in defined_ids(site):
        if element_id in seen:
            yield file, f"{element_id} is already defined in {seen[element_id]}"
            continue
        seen[element_id] = file
        expected = home(element_id)
        if expected is None:
            yield file, f"{element_id} matches no ID scheme"
            continue
        if pages[file].kind != expected.kind:
            yield file, f"{element_id} belongs to a {expected.kind} page"
        if not file.startswith("content/") or not expected.where.fullmatch(file.removeprefix("content/")):
            yield file, f"{element_id} must be defined in {expected.hint}"
        record = criterion.group(1) if (criterion := CRITERION_ID.match(element_id)) else element_id
        if match := RECORD_ID.match(record):
            scheme, number = match.groups()
            if len(number) != SCHEMES[scheme][1]:
                yield file, f"{element_id} needs a {SCHEMES[scheme][1]}-digit number"
    for p in site.pages:
        if not p.error and p.kind in RECORD_KINDS and p.is_page:
            yield from record_page(p)


BLOCK_START = re.compile(r"#{1,6}[ \t]|[-*+][ \t]|\d+[.)][ \t]|>|\||```|~~~|\{%")


def lead(section_text: str) -> str:
    """The first block of a section when it is a paragraph, else the empty string."""
    block = []
    for line in section_text.strip().splitlines():
        if not line.strip():
            break
        block.append(line.strip())
    return "" if not block or BLOCK_START.match(block[0]) else " ".join(block)


def record_page(p: Page) -> Iterator[Finding]:
    records = [r["id"] for r in p.records if isinstance(r.get("id"), str)]
    sections = headed_sections(p.body, 2)
    expected = [r.lower() for r in records]
    for position, section in enumerate(sections):
        if section.id is None:
            yield p.file, f"the heading '## {section.title}' has no {{#id}}: write '## <title> {{#<id in lower case>}}'"
        elif position >= len(expected):
            yield p.file, f"the heading '## {section.title}' is no record: nothing follows the last record"
        elif section.id != expected[position]:
            yield p.file, f"the heading '## {section.title}' is {{#{section.id}}} where record {records[position]} is due ({{#{expected[position]}}})"
        elif not 20 <= len(lead(section.text)) <= 240:
            yield p.file, f"the first block under '## {section.title}' must be a paragraph of 20 to 240 characters"
    for position in range(len(sections), len(expected)):
        yield p.file, f"record {records[position]} has no '## <title> {{#{expected[position]}}}' section"
    order = [(i, id_order(i)) for i in records]
    for (before, a), (after, b) in zip(order, order[1:]):
        if a is not None and b is not None and b <= a:
            yield p.file, f"records are in ID order: {after} comes after {before}"
    match = ADR_PAGE.fullmatch(p.path)
    if p.kind == "adr" and match and match.group(1):
        prefixes = container_components(match.group(1))
        for record in p.records:
            if not any(e.startswith(prefixes) for e in as_list(record.get("elements"))):
                yield p.file, f"record {record.get('id')}: elements name no component of the container {match.group(1)}"


# --- R3: references ----------------------------------------------------------------------------

LINK_KEYS = ("requirements", "threats", "elements")
LINK_PREFIX = {"requirements": ("REQ-F-", "NFR-"), "threats": ("THR-",), "elements": ("ctx.", "ctr.", "cmp.")}


def written_links(p: Page) -> Iterator[tuple[str, str, list[str]]]:
    """(owner, key, IDs) of every link a page writes: a record's keys."""
    for record in p.records:
        for key in LINK_KEYS:
            if key in record:
                yield str(record.get("id", p.file)), key, as_list(record[key])


def r3(site: Site) -> Iterator[Finding]:
    """Every ID a page names is defined. The requirements key takes requirement IDs, never a criterion's; a feature
    record's acceptance lists criteria of the requirements it lists."""
    known = {i for i, _ in defined_ids(site)}
    for p in site.pages:
        for owner, key, values in written_links(p):
            for value in values:
                if not value.startswith(LINK_PREFIX[key]):
                    yield p.file, f"{owner} {key}: {value} is not a {key} ID"
                elif key == "requirements" and CRITERION_ID.match(value):
                    yield p.file, f"{owner} {key}: {value} is a criterion, not a requirement ID"
                elif value not in known:
                    yield p.file, f"{owner} {key}: {value} is not defined by any page"
        if p.kind == "feature":
            for record in p.records:
                yield from acceptance(p, record, known)
        for value in REF_CALL.findall(p.body):
            if value not in known:
                yield p.file, f"<ref id=\"{value}\" />: no page defines {value}"


def acceptance(p: Page, record: dict, known: set[str]) -> Iterator[Finding]:
    owner = record.get("id", p.file)
    listed = set(as_list(record.get("requirements")))
    for value in as_list(record.get("acceptance")):
        if not (match := CRITERION_ID.match(value)):
            yield p.file, f"{owner} acceptance: {value} is not a criterion ID"
        elif value not in known:
            yield p.file, f"{owner} acceptance: {value} is not defined by any page"
        elif match.group(1) not in listed:
            yield p.file, f"{owner} acceptance: {value} is a criterion of {match.group(1)}, which this feature does not list"


# --- R4: requirements are delivered (only under --complete: features arrive after the requirements) ---


def r4(site: Site) -> Iterator[Finding]:
    by_feature = {i for _, record in record_pairs(site.by_kind("feature")) for i in as_list(record.get("requirements"))}
    by_record = {
        i for _, record in record_pairs(site.by_kind("control") + site.by_kind("adr")) for i in as_list(record.get("requirements"))
    }
    for p, record in record_pairs(site.by_kind("requirement")):
        req_id = record.get("id")
        if not isinstance(req_id, str):
            continue
        if req_id.startswith("REQ-F-") and req_id not in by_feature:
            yield p.file, f"{req_id} is not in the requirements of any feature"
        elif req_id.startswith("NFR-") and req_id not in by_feature | by_record:
            yield p.file, f"{req_id} is not in the requirements of any feature, control or ADR"


# --- R5: ADRs ----------------------------------------------------------------------------------

ADR_STATUS = ("proposed", "accepted", "superseded")


def valid_date(v: object) -> bool:
    if isinstance(v, datetime.date):
        return True
    try:
        return isinstance(v, str) and bool(re.fullmatch(r"\d{4}-\d{2}-\d{2}", v)) and bool(datetime.date.fromisoformat(v))
    except ValueError:
        return False


def r5(site: Site) -> Iterator[Finding]:
    """An ADR record, on either kind of page, has its keys and text under its four ### headings; no draft is exempt."""
    for p in site.by_kind("adr"):
        sections = {s.id: s for s in headed_sections(p.body, 2) if s.id}
        for e in p.records:
            label = e.get("id")
            if isinstance(label, str) and label.lower() in sections:
                subsections = {s.title: s.text for s in headed_sections(sections[label.lower()].text, 3)}
                for heading in ADR_HEADINGS:
                    if not body_words(subsections.get(heading, "")):
                        yield p.file, f"{label}: no text under '### {heading}' (an ADR has all four headings filled)"
            if e.get("status") not in ADR_STATUS:
                yield p.file, f"{label}: status must be one of {', '.join(ADR_STATUS)}"
            if not valid_date(e.get("date")):
                yield p.file, f"{label}: date must be a date (YYYY-MM-DD)"


# --- R6: the C4 model and its views ------------------------------------------------------------


def r6(site: Site) -> Iterator[Finding]:
    on_pages = {alias(e["id"]): (e["id"], p.file) for p in site.pages for e in elements_of(p) if isinstance(e.get("id"), str)}
    in_model = set(ELEMENT_MACRO.findall(site.model)) if site.model is not None else set()
    for name in sorted(in_model - on_pages.keys()):
        yield "diagrams/model.puml", f"{name} is defined in the model but no view page defines the element"
    for name, (element_id, file) in sorted(on_pages.items()):
        if name not in in_model:
            yield file, f"element {element_id} has no alias {name} in diagrams/model.puml"
    called: set[str] = set()
    for view, source in site.views.items():
        file = f"diagrams/{view}.puml"
        calls = {c for c in PROCEDURE_CALL.findall(source) if c in in_model or c in on_pages}
        written = set(ELEMENT_MACRO.findall(source))
        called |= calls
        for name in sorted(written):
            yield file, f"defines {name} itself: an element is defined only in model.puml and called as ${name}()"
        shown = calls | written
        if len(shown) > MAX_VIEW_ELEMENTS:
            yield file, f"shows {len(shown)} elements, at most {MAX_VIEW_ELEMENTS}"
        for end in sorted({a for pair in REL_MACRO.findall(source) for a in pair}):
            if end not in in_model and end not in on_pages:
                yield file, f"Rel endpoint {end} is not a defined element"
            elif end not in shown:
                yield file, f"Rel endpoint {end} is not shown in this view: call ${end}()"
    for name, (element_id, file) in sorted(on_pages.items()):
        if name not in called:
            yield file, f"element {element_id} is not called by any view"


# --- R7: threats are controlled or known gaps --------------------------------------------------


def r7(site: Site) -> Iterator[Finding]:
    mitigated = {t for _, record in record_pairs(site.by_kind("control")) for t in as_list(record.get("threats"))}
    gaps = next((p for p in site.pages if p.path == "specification/security/known-gaps.md"), None)
    for p, record in record_pairs(site.by_kind("threat")):
        threat = record.get("id")
        if not isinstance(threat, str) or threat in mitigated:
            continue
        if record.get("status") != "accepted-gap":
            yield p.file, f"{threat} is in the threats of no control and is not an accepted-gap"
        elif gaps is None or threat not in gaps.body:
            yield p.file, f"{threat} is an accepted-gap that content/specification/security/known-gaps.md does not reference"


# --- R8: lead, audience, takeaways (a view has none: R17) -------------------------------------------------------------


def r8(site: Site) -> Iterator[Finding]:
    """The root and the card sections are no page: they have no audience or takeaways. A page has a lead and an audience.
    Only the feature page has a Takeaways callout, one per record, of at most three bullets."""
    for p in site.pages:
        if p.error or not p.is_page:
            continue
        if p.kind not in ("feature", "view") and TAKEAWAYS.search(p.body):
            yield p.file, f"a takeaways block is for a feature page only, not kind {p.kind}"
        for block in TAKEAWAYS.findall(p.body):
            if (bullets := len(BULLET.findall(block))) > MAX_TAKEAWAYS:
                yield p.file, f"a takeaways block has {bullets} bullets, at most {MAX_TAKEAWAYS}"
        if not p.extra:
            continue
        if not (isinstance(p.fm.get("description"), str) and p.fm["description"].strip()):
            yield p.file, "no lead: description is empty"
        if not p.extra.get("audience"):
            yield p.file, "no audience"
        if p.kind == "feature":
            for section in headed_sections(p.body, 2):
                if not TAKEAWAYS.search(section.text):
                    yield p.file, f"the section '## {section.title}' has no takeaways block (one per feature)"


# --- R9: diagrams ------------------------------------------------------------------------------


def r9(site: Site) -> Iterator[Finding]:
    used = set()
    for p in site.pages:
        for src in DIAGRAM_CALL.findall(p.body):
            used.add(src)
            if src not in site.views:
                yield p.file, f"<diagram src=\"{src}\" />: diagrams/{src}.puml does not exist"
        diagram = p.extra.get("diagram") if p.kind == "view" else None
        if isinstance(diagram, str) and diagram not in site.views:
            yield p.file, f"extra.diagram: diagrams/{diagram}.puml does not exist"
    for view in site.views:
        if view not in used:
            yield f"diagrams/{view}.puml", "no page shows this view with <diagram src=... />"
    for svg in site.svgs:
        if svg not in site.views:
            yield f"static/diagrams/{svg}.svg", f"no diagrams/{svg}.puml renders it: remove it"


# --- R10: links into the repository ------------------------------------------------------------


def body_refs(body: str, repository: str) -> Iterator[str]:
    """The repository-relative paths of the links a body writes to files and directories, each with its optional #anchor."""
    if repository:
        # GitHub matches the owner and repository in any case; the path after main is exact
        for match in re.finditer(re.escape(repository) + r"/(?:blob|tree)/main/([^\s)\]>\"'`]+)", body, re.I):
            yield match.group(1).rstrip(".,;:")


def url_of(p: Page) -> str:
    """The page's URL path under base_url, without slashes at either end."""
    parts = p.path.removesuffix(".md").split("/")
    if parts[-1] == "_index":
        parts.pop()
    return "/".join(parts)


def relative_links(site: Site, p: Page) -> Iterator[str]:
    """The relative links of a body that do not resolve to a file of static/: neither Zola nor R10 checks them."""
    body = html.unescape(CODE.sub("", p.body))
    for link in (*RELATIVE_LINK.findall(body), *REFERENCE_LINK.findall(body), *HTML_LINK.findall(body)):
        path = link.split("#")[0].split("?")[0]
        resolved = posixpath.normpath(posixpath.join(url_of(p), path)) if not link.startswith("/") else ".."
        top = resolved.split("/")[0]
        if top == ".." or top not in site.static_dirs:
            yield link


def r10(site: Site) -> Iterator[Finding]:
    package = site.repo_root / "cli" / "package.json"
    if site.footer_note is not None and package.is_file():
        version = str(json.loads(package.read_text(encoding="utf-8")).get("version"))
        if site.footer_note != f"Sauron {version}":
            yield "config.toml", f"footer note {site.footer_note!r} is not 'Sauron {version}': Sauron and cli/package.json's version"
    for p in site.pages:
        for link in relative_links(site, p):
            yield p.file, (
                f"relative link {link} is not a file of static/: link a page of the site with @/"
            )
        for ref in body_refs(p.body, site.repository):
            path = ref.partition("#")[0]
            if not path or path.startswith(("/", "http:", "https:")):
                yield p.file, f"{ref} must be a path relative to the repository root"
                continue
            if not (site.repo_root / path).exists():
                yield p.file, f"{path} does not exist in the repository"


# --- R11: no placeholders ----------------------------------------------------------------------

# what a release never says (V1)
RETIRED = re.compile(r"reverse-engineered|not yet reviewed", re.I)


def r11(site: Site) -> Iterator[Finding]:
    for p in site.pages:
        for chunk in p.text_fields():
            plain = CODE.sub("", chunk)
            if match := PLACEHOLDER.search(plain):
                yield p.file, f"contains the placeholder '{match.group(0)}'"
                break
            if match := RETIRED.search(plain):
                yield p.file, f"contains '{match.group(0)}', which a release page never says"
                break
            if match := GONE_CALL.search(plain):
                yield p.file, f"calls '{match.group(0)}', a component that is gone: use devlab.details or devlab.callout"
                break
    for chunk in glossary_strings(site):
        plain = CODE.sub("", chunk)
        if match := PLACEHOLDER.search(plain):
            yield GLOSSARY, f"contains the placeholder '{match.group(0)}'"
        elif match := RETIRED.search(plain):
            yield GLOSSARY, f"contains '{match.group(0)}', which a release page never says"


# --- R12: no references to source lines (V7) ---------------------------------------------------

FENCE = re.compile(r"(?ms)^[ \t]*(`{3,}|~{3,})[ \t]*([^\n]*)\n(.*?)(?:^[ \t]*\1|\Z)")
# A line anchor (#L12) is refused on any file, Makefile and Dockerfile included; ':12' only after
# a source extension or one of those names, so that ports and scenario ids pass.
SOURCE_LINE = re.compile(rf"[\w./-]*(?:[\w-]\.(?:{SOURCE_EXTENSIONS})|Makefile|Dockerfile):\d+(?!\w)|[\w./-]*[\w-]#L\d+(?!\w)")
SOURCE_LANGUAGES = {"go": "go", "golang": "go", "proto": "proto", "protobuf": "proto"}


def fence_language(info: str) -> str:
    """The language of a fence's info string; Zola joins its annotations with commas (go,linenos)."""
    words = re.split(r"[\s,]+", info.strip())
    return words[0].lower() if words else ""


def front_matter_strings(value: object) -> Iterator[str]:
    if isinstance(value, str):
        yield value
    elif isinstance(value, dict):
        for item in value.values():
            yield from front_matter_strings(item)
    elif isinstance(value, list):
        for item in value:
            yield from front_matter_strings(item)


def r12(site: Site) -> Iterator[Finding]:
    for p in site.pages:
        for chunk in (*front_matter_strings(p.fm), FENCE.sub("", p.body)):
            if match := SOURCE_LINE.search(chunk):
                yield p.file, f"'{match.group(0)}' refers to a line of source: name the file or the symbol, never a line"
                break
        if p.path not in CODE_PAGES:
            for fence in FENCE.finditer(p.body):
                if language := SOURCE_LANGUAGES.get(fence_language(fence.group(2))):
                    yield p.file, f"a fenced {language} block is only allowed on the code pages {', '.join(CODE_PAGES)}"
                    break


# --- R13: the collections and the shapes of a section (V2) ---------------------------------------


def r13(site: Site) -> Iterator[Finding]:
    """A top-level directory of content/ is a collection, registered in config.toml and linked once in the
    navigation after Home. A section is a card section (exactly its keys; a lead, no body, no
    [extra]) or a page of the site (a body); a section sets template docs.html and a collection root also
    page_template; no page shares its path with a section directory; the root is the landing alone."""
    root = next((p for p in site.pages if p.is_root and not p.error), None)
    if root is not None:
        yield from root_landing(site, root)
    yield from collections(site)
    paths = {p.path for p in site.pages}
    for p in site.pages:
        if p.is_section and not p.error:
            yield from section_shape(p)
        page_path = p.path.removesuffix("/_index.md") + ".md"
        if p.is_section and page_path in paths:
            yield p.file, f"{page_path} shares its path with this section: a page and a section of one URL show twice"


def section_shape(p: Page) -> Iterator[Finding]:
    fm, f = p.fm, p.file
    collection_root = p.path.count("/") == 1
    keys = (*CARD_KEYS, *(("page_template",) if collection_root else ()))
    for key in keys:
        if key not in fm:
            yield f, f"'{key}' is missing: a section _index.md has {', '.join(keys)}"
    if p.is_card:
        for key in fm:
            if key not in keys:
                hint = " (a section with a body is a page)" if key == "extra" else ""
                yield f, f"'{key}' is not allowed in a card section: it has exactly {', '.join(keys)}{hint}"
        description = fm.get("description")
        low, high = CARD_DESCRIPTION
        if "description" in fm and not (isinstance(description, str) and low <= len(description) <= high):
            yield f, f"the description of a card section must be {low} to {high} characters"
    elif not collection_root and "page_template" in fm:
        yield f, "page_template is only allowed on the root of a collection"
    if "sort_by" in fm and fm["sort_by"] != "weight":
        yield f, 'sort_by must be "weight"'
    if "template" in fm and fm["template"] != SECTION_TEMPLATE:
        yield f, f'template must be "{SECTION_TEMPLATE}": a section without it renders no sidebar'
    if collection_root and "page_template" in fm and fm["page_template"] != COLLECTION_PAGE_TEMPLATE:
        yield f, f'page_template must be "{COLLECTION_PAGE_TEMPLATE}"'


def root_landing(site: Site, p: Page) -> Iterator[Finding]:
    """The root _index.md: title, description, sort_by and [extra.devlab.home], no body."""
    keys = ", ".join(ROOT_KEYS)
    for key in p.fm:
        if key not in ROOT_KEYS:
            yield p.file, f"'{key}' is not allowed in the root _index.md: it has {keys}, and extra holds extra.devlab.home alone"
    for key in ("title", "description", "sort_by"):
        if key not in p.fm:
            yield p.file, f"'{key}' is missing: the root _index.md has {keys}"
    if p.has_body:
        yield p.file, "the root _index.md must have no body: the landing blocks of [extra.devlab.home] are the page"
    for key in p.extra:
        if key != "devlab":
            yield p.file, f"extra.{key} is not allowed in the root _index.md: extra holds extra.devlab.home alone"
    devlab = p.extra.get("devlab")
    if isinstance(devlab, dict):
        for key in devlab:
            if key != "home":
                yield p.file, f"extra.devlab.{key} is not allowed in the root _index.md: extra holds extra.devlab.home alone"
    home = devlab.get("home") if isinstance(devlab, dict) else None
    if not isinstance(home, dict):
        yield p.file, "extra.devlab.home is missing: it holds the landing blocks"
        return
    pages = {q.path for q in site.pages if not q.error}
    blocks = home.get("blocks")
    for block in blocks if isinstance(blocks, list) else []:
        items = block.get("items") if isinstance(block, dict) else None
        for item in items if isinstance(items, list) else []:
            target = item.get("path") if isinstance(item, dict) else None
            if isinstance(target, str):
                path = target.partition("#")[0]
                if not path.startswith("@/") or path.removeprefix("@/") not in pages:
                    yield p.file, f"landing item {target}: a path is @/ and a file of content/"


def collections(site: Site) -> Iterator[Finding]:
    """config.toml registers exactly the top-level directories of content/, each linked once after Home."""
    if not site.configured:
        return
    directories = sorted({p.path.split("/")[0] for p in site.pages if "/" in p.path})
    for name in directories:
        if not any(p.path == f"{name}/_index.md" for p in site.pages):
            yield f"content/{name}", f"{name}/_index.md is missing: a top-level directory is a collection"
        if name not in site.collections:
            yield "config.toml", f"{name} is a top-level directory of content/: register it in [extra.devlab.collections.{name}]"
    for name, table in site.collections.items():
        if name not in directories:
            yield "config.toml", f"[extra.devlab.collections.{name}] names no top-level directory of content/"
        elif not (isinstance(table, dict) and table.get("section") == f"{name}/_index.md"):
            yield "config.toml", f"[extra.devlab.collections.{name}] needs section = \"{name}/_index.md\""
    links = [link for link in site.navigation if isinstance(link, dict)]
    if not links or links[0].get("path") != "/":
        yield "config.toml", "the first navigation link is Home: { name = \"Home\", path = \"/\" }"
    linked = [link.get("collection") for link in links[1:]]
    for name in site.collections:
        if linked.count(name) != 1:
            yield "config.toml", f"collection {name} is linked {linked.count(name)} times in [extra.devlab.navigation], once is needed"
    for name in linked:
        if name not in site.collections:
            yield "config.toml", f"the navigation links {name!r}, which is no registered collection"


# --- R14: a published page says something (V10) ------------------------------------------------

COMPONENT_TAG = re.compile(r"(?s)\{%.*?%\}|\{\{.*?\}\}|<!--.*?-->")


def body_words(body: str) -> int:
    """The words of a body outside headings (fenced blocks keep their lines), component tags and HTML comments."""
    lines, fenced = [], False
    for line in COMPONENT_TAG.sub(" ", body).splitlines():
        if line.lstrip().startswith(("```", "~~~")):
            fenced = not fenced
        elif fenced or not re.match(r"#{1,6}(\s|$)", line):
            lines.append(line)
    return sum(1 for word in " ".join(lines).split() if re.search(r"\w", word))


def r14(site: Site) -> Iterator[Finding]:
    """A page says something, and so does each record of a record page, and the paragraph that opens the page. The root
    and the card sections are exempt; a section with a body is not."""
    for p in site.pages:
        if p.error or not p.is_page or p.fm.get("draft") is True:
            continue
        words = body_words(p.body)
        if words < MIN_BODY_WORDS:
            yield p.file, f"the body has {words} words outside headings and component tags, at least {MIN_BODY_WORDS} are needed (or draft = true)"
        if p.kind in RECORD_KINDS:
            opening = re.split(r"(?m)^##[ \t]", p.body, maxsplit=1)[0]
            if (opening_words := body_words(opening)) < MIN_BODY_WORDS:
                yield p.file, f"the paragraph before the first record has {opening_words} words, at least {MIN_BODY_WORDS} are needed"
            for section in headed_sections(p.body, 2):
                if (section_words := body_words(section.text)) < MIN_BODY_WORDS:
                    yield p.file, f"the section '## {section.title}' has {section_words} words outside headings and component tags, at least {MIN_BODY_WORDS} are needed"


# --- R15: no pointers to the repository ----------------------------------------------------------


def prose_strings(p: Page) -> Iterator[str]:
    """The text a reader sees: title, description, body and the front matter strings that are text (not paths)."""
    yield from (v for v in (p.fm.get("title"), p.fm.get("description"), p.body) if isinstance(v, str))
    for key, value in p.extra.items():
        if key == "records":
            for record in p.records:
                yield from record_strings(record)
        elif key != "elements":
            yield from front_matter_strings(value)
    for e in elements_of(p):
        for key, value in e.items():
            if key != "page":
                yield from front_matter_strings(value)


def repository_links(text: str, repository: str) -> Iterator[tuple[bool, str]]:
    """Every link into the repository, by any scheme, on github.com with or without www, or on
    raw.githubusercontent.com: whether it is written with the repository's own address, and the path after the
    address (the empty string for the address alone)."""
    if not repository:
        return
    named = re.fullmatch(r"https?://(?:www\.)?github\.com/([\w.-]+?)/([\w.-]+?)/?", repository, re.I)
    if named:
        owner, name = (re.escape(part) for part in named.groups())
        host = r"(?:https?:)?//(?:(?:www\.)?github\.com|raw\.githubusercontent\.com)"
        address = rf"{host}/{owner}/{name}(?:\.git)?"
    else:
        address = re.escape(repository)
    for match in re.finditer(rf"({address})(?![\w.-])(?:/([^\s)\]>\"'`]*))?", text, re.I):
        yield match.group(1).lower() == repository.rstrip("/").lower(), (match.group(2) or "").rstrip(".,;:")


def kept_link(p: Page, own: bool, link: str) -> bool:
    """The two links into the repository a page keeps, written with the repository's own address: the .proto contract
    of the plugin on main, whose existence R10 checks, and the advisory form."""
    if not own:
        return False
    path = link.partition("#")[0].partition("?")[0]
    return (p.path == CONTRACT_PAGE and path.startswith("blob/main/") and path.endswith(CONTRACT_SUFFIX)) or (
        p.path == ADVISORY_PAGE and link.startswith(ADVISORY_PATH)
    )


def r15(site: Site) -> Iterator[Finding]:
    """A page points at no file of the repository: outside fenced blocks it says neither README nor CONSTITUTION, in
    any case, nor ARCHITECTURE.md, DECISIONS.md or AGENTS.md, in its body or in a front matter string, and it links the repository, on any GitHub host, only for the
    .proto contract on main from the plugin contract page and the advisory form on Reporting. Outside fenced blocks and the code pages it names no
    Go file and no test function."""
    for p in site.pages:
        for chunk in (*front_matter_strings(p.fm), p.body):
            for line in FENCE.sub("", chunk).splitlines():
                # as rendered first, so that an entity or a tag between two letters hides no word
                for text in (INVISIBLE.sub("", html.unescape(line)), line):
                    if match := REPOSITORY_FILES.search(text):
                        around = text[max(0, match.start() - 30) : match.end() + 30].strip()
                        yield p.file, (
                            f"'{match.group(0)}' names a file of the repository (...{around}...): "
                            "state the fact or link the page of the site that holds it"
                        )
                        break
            for own, link in repository_links(html.unescape(chunk), site.repository):
                if not kept_link(p, own, link):
                    yield p.file, (
                        f"{link or site.repository} is a link into the repository: only the .proto contract on the plugin "
                        "contract page and the advisory form on Reporting stay"
                    )
        if p.path in CODE_PAGES:
            continue
        for chunk in prose_strings(p):
            open_text = FENCE.sub("", chunk)
            if match := GO_FILE.search(open_text) or TEST_FUNCTION.search(open_text):
                yield p.file, f"'{match.group(0)}' names code: name the component or the type, never a Go file or a test function"
                break
    for chunk in glossary_strings(site):
        for text in (INVISIBLE.sub("", html.unescape(chunk)), chunk):
            if match := REPOSITORY_FILES.search(text):
                yield GLOSSARY, f"'{match.group(0)}' names a file of the repository: state the fact or link the page of the site that holds it"
                break
        for own, link in repository_links(html.unescape(chunk), site.repository):
            yield GLOSSARY, f"{link or site.repository} is a link into the repository: a term links a page of the site"
        if match := GO_FILE.search(chunk) or TEST_FUNCTION.search(chunk):
            yield GLOSSARY, f"'{match.group(0)}' names code: name the component or the type, never a Go file or a test function"


# --- R16: acceptance criteria (S4) -------------------------------------------------------------


def r16(site: Site) -> Iterator[Finding]:
    """A requirement record has 1+ [[extra.records.criteria]] tables with exactly id, given, when and then, id first,
    each a non-empty string; each id is the requirement's ID and a number, above the previous criterion's (a gap is
    allowed)."""
    for p, record in record_pairs(site.by_kind("requirement")):
        requirement = record.get("id")
        if not isinstance(requirement, str):
            continue  # R1 reports it
        criteria = record.get("criteria")
        if not isinstance(criteria, list) or not criteria:
            yield p.file, f"{requirement}: needs 1+ [[extra.records.criteria]] tables"
            continue
        if not all(isinstance(c, dict) for c in criteria):
            yield p.file, f"{requirement}: criteria must be an array of tables"
            continue
        previous = 0
        for position, criterion in enumerate(criteria, start=1):
            label = criterion.get("id") if isinstance(criterion.get("id"), str) and criterion["id"].strip() else f"#{position}"
            if list(criterion)[:1] != ["id"] and "id" in criterion:
                yield p.file, f"criterion {label}: 'id' is its first key"
            for key in criterion:
                if key not in CRITERION_KEYS:
                    yield p.file, f"criterion {label}: unknown key '{key}'"
            for key in CRITERION_KEYS:
                if text(criterion.get(key)):
                    yield p.file, f"criterion {label}: '{key}' must be a non-empty string"
            if not isinstance(criterion.get("id"), str):
                continue
            number = criterion["id"].removeprefix(f"{requirement}.")
            if not re.fullmatch(r"[1-9]\d*", number) or criterion["id"] != f"{requirement}.{number}":
                yield p.file, f"criterion {label}: id must be {requirement}.<n>, n a number from 1"
            elif int(number) <= previous:
                yield p.file, f"criterion {label}: its number must be above the previous criterion's"
            else:
                previous = int(number)


# --- R17: the shape of a view page (S6) ---------------------------------------------------------

VIEW_HEADINGS = ("legend", "relationships", "notes", "zoom")
FROM_TO_TABLE = re.compile(r"(?im)^[ \t]*\|?[ \t]*From[ \t]*\|[ \t]*To[ \t]*(?:\||$)")
ELEMENT_TEXT = re.compile(r"\b(?:ctx|ctr)\.[a-z0-9]+\b|\bcmp\.(?:run|int|host|sdk)\.[a-z0-9]+\b")
REF_TAG = re.compile(r"<ref\b[^>]*>")


def r17(site: Site) -> Iterator[Finding]:
    for p in site.pages:
        if p.error:
            continue
        if p.kind == "view":
            open_text = FENCE.sub("", p.body)
            if TAKEAWAYS.search(p.body):
                yield p.file, "a view page has no takeaways block: the lead and the intro say it"
            for line in open_text.splitlines():
                if (match := re.match(r"#{1,6}[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$", line)) and match.group(1).lower() in VIEW_HEADINGS:
                    yield p.file, f"a view page has no '{match.group(1)}' heading"
            if FROM_TO_TABLE.search(open_text):
                yield p.file, "a view page has no From | To table: the relationships are prose after the diagram"
        for chunk in (p.fm.get("title"), p.fm.get("description"), REF_TAG.sub(" ", p.body)):
            if isinstance(chunk, str) and (match := ELEMENT_TEXT.search(chunk)):
                yield p.file, f"'{match.group(0)}' is an element ID: show the name, or link it with <ref id=... />"
                break


# --- R18: the links the READMEs and rule files make into the site -----------------------------------


def r18(site: Site) -> Iterator[Finding]:
    """Every link to base_url in the files of SITE_LINKERS names a page of content/, a section with a body or a card
    section; its fragment is an explicit heading id, a record or criterion anchor or an element ID of that page."""
    if not site.base_url:
        return
    pages = {url_of(p): p for p in site.pages if not p.error}
    link = re.compile(re.escape(site.base_url) + r"(?![\w.-])([^\s)\]>\"'`<]*)")
    for file in (f for name in SITE_LINKERS for f in sorted(site.repo_root.glob(name))):
        name = file.relative_to(site.repo_root).as_posix()
        for match in link.finditer(file.read_text(encoding="utf-8")):
            target = match.group(1).rstrip(".,;:")
            path, _, fragment = target.partition("#")
            path = unquote(path).strip("/")
            if path not in pages:
                yield name, f"{site.base_url}{target} names no page of content/"
            elif fragment and unquote(fragment) not in page_anchors(pages[path]):
                yield name, f"{site.base_url}{target}: {pages[path].path} has no heading id, record, criterion or element ID {fragment}"


# --- R19: the web app's tokens the site copies ---------------------------------------------------------

SITE_STYLES = "sass/site.scss"
APP_TOKENS = "webapp/src/styles/tokens.css"  # relative to the repository root
# each copy mixin of site.scss, with the selector of the tokens.css block it copies (whitespace removed)
TOKEN_BLOCKS = {"app-dark": ':root,[data-theme="dark"]', "app-light": '[data-theme="light"]', "app-base": ":root"}
CSS_BLOCK = re.compile(r"([^{}]+)\{([^{}]*)\}")
CSS_DECLARATION = re.compile(r"(--[\w-]+)\s*:\s*([^;]+);")
TOKEN_MIXIN = re.compile(r"@mixin\s+(app-[a-z]+)\s*\{([^{}]*)\}")


def custom_properties(block: str) -> dict[str, str]:
    return {name: re.sub(r"\s+", "", value).lower() for name, value in CSS_DECLARATION.findall(block)}


def r19(site: Site) -> Iterator[Finding]:
    """Every custom property an @mixin app-dark, app-light or app-base of sass/site.scss declares has the value of the same block of the web app's tokens.css."""
    styles = site.root / SITE_STYLES
    if not styles.exists():
        return
    tokens = site.repo_root / APP_TOKENS
    if not tokens.exists():
        yield SITE_STYLES, f"copies {APP_TOKENS}, which does not exist"
        return
    css = re.sub(r"/\*.*?\*/", "", tokens.read_text(encoding="utf-8"), flags=re.S)
    scss = re.sub(r"/\*.*?\*/", "", styles.read_text(encoding="utf-8"), flags=re.S)
    scss = re.sub(r"(?m)^[ \t]*//.*$", "", scss)
    app = {re.sub(r"\s+", "", selector): custom_properties(body) for selector, body in CSS_BLOCK.findall(css)}
    mixins = {name: custom_properties(body) for name, body in TOKEN_MIXIN.findall(scss)}
    for name, selector in TOKEN_BLOCKS.items():
        if name not in mixins:
            yield SITE_STYLES, f"no @mixin {name} copying the {selector} block of {APP_TOKENS}"
            continue
        for prop, value in mixins[name].items():
            if prop not in app.get(selector, {}):
                yield SITE_STYLES, f"{prop} of @mixin {name} is not a token of that block of {APP_TOKENS}"
            elif app[selector][prop] != value:
                yield SITE_STYLES, f"{prop} of @mixin {name} is {value}, {APP_TOKENS} has {app[selector][prop]}"


# --- R20: one record per ADR number --------------------------------------------------------------------

ADR_FILE = re.compile(r"(\d{4})-.+\.md")


def r20(site: Site) -> Iterator[Finding]:
    """A record ID the site defines has no docs/adr/NNNN-*.md file: adr/ holds only records never published."""
    unpublished = {m.group(1): f.name for f in sorted((site.root / "adr").glob("*.md")) if (m := ADR_FILE.fullmatch(f.name))}
    for p, record in record_pairs(site.by_kind("adr")):
        number = str(record.get("id", "")).removeprefix("ADR-")
        if number in unpublished:
            yield p.file, f"{record['id']} is also adr/{unpublished[number]}: a number has one record, so rewrite a published one in place"


# --- R21: a record cites only records before it ---------------------------------------------------------

ADR_CITATION = re.compile(r"\badr-(\d{4})\b", re.IGNORECASE)


def r21(site: Site) -> Iterator[Finding]:
    """A record cites a record of its own number or a higher one: records read in order, so none cites forward."""
    cases = [
        (p.file, section.id.removeprefix("adr-"), section.text)
        for p in site.by_kind("adr")
        for section in headed_sections(p.body, 2)
        if section.id and ADR_FILE.fullmatch(f"{section.id.removeprefix('adr-')}-x.md")
    ]
    cases += [
        (f"adr/{f.name}", m.group(1), f.read_text(encoding="utf-8"))
        for f in sorted((site.root / "adr").glob("*.md"))
        if (m := ADR_FILE.fullmatch(f.name))
    ]
    for file, number, body in cases:
        later = sorted({c for c in ADR_CITATION.findall(body) if c > number})
        if later:
            yield file, f"ADR-{number} cites {', '.join(f'ADR-{c}' for c in later)}: a record cites only records numbered before it"


# --- R22: the Claude skill ------------------------------------------------------------------------------

SKILL_NAME = re.compile(r"[a-z0-9]+(?:-[a-z0-9]+)*")
SKILL_RESERVED = re.compile(r"claude|anthropic")
SKILL_FRONT = re.compile(r"\A---\n(.*?)\n---\n(.*)\Z", re.S)
SKILL_DESCRIPTION_MAX = 1024  # characters, below
SKILL_BODY_MAX = 5000  # words of SKILL.md's body, below
SKILL_LINK = re.compile(r"\]\((?![a-zA-Z][a-zA-Z0-9+.-]*:|#)([^)\s]+)\)|`((?:references|assets)/[^`\s]+)`")
SKILL_CODE = re.compile(r"`([a-z]+(?:_[a-z]+)+)`")
SKILL_FENCE = re.compile(r"(?m)^[ \t]*(?:```|~~~)[ \t]*(?:gherkin|feature|cucumber)\b", re.I)
MCP_TOOLS = "cli/internal/console/server/mcp/testdata/golden/tools.json"  # relative to the repository root; the server's test holds it to the binary


def front_keys(front: str) -> dict[str, str]:
    """The top-level `key: value` lines of a YAML frontmatter, as text; a nested key is left out."""
    return {m.group(1): m.group(2).strip() for m in re.finditer(r"(?m)^([A-Za-z][\w-]*):[ \t]*(.*)$", front)}


def skill_source(site: Site, folder: Path, tools: set[str]) -> Iterator[Finding]:
    name = folder.name
    rel = f"skill/{name}"
    if not SKILL_NAME.fullmatch(name) or SKILL_RESERVED.search(name):
        yield rel, "a skill's folder name is kebab-case and holds neither claude nor anthropic"
    for f in sorted(folder.rglob("*")):
        if f.name.lower() == "readme.md":
            yield f"{rel}/{f.relative_to(folder).as_posix()}", "a skill holds no README.md: its documentation is SKILL.md and references/"
    skill_md = folder / "SKILL.md"
    if not skill_md.is_file():
        yield rel, "a skill has a SKILL.md"
        return
    match = SKILL_FRONT.match(skill_md.read_text(encoding="utf-8"))
    if not match:
        yield f"{rel}/SKILL.md", "SKILL.md opens with a frontmatter between --- lines"
        return
    keys, body = front_keys(match.group(1)), match.group(2)
    if keys.get("name") != name:
        yield f"{rel}/SKILL.md", f"name {keys.get('name')!r} is not the folder's name {name!r}"
    description = keys.get("description", "")
    if not description:
        yield f"{rel}/SKILL.md", "description, on one line, says what the skill does and when to use it"
    if len(description) >= SKILL_DESCRIPTION_MAX:
        yield f"{rel}/SKILL.md", f"description is {len(description)} characters: under {SKILL_DESCRIPTION_MAX}"
    if re.search(r"[<>]", match.group(1)):
        yield f"{rel}/SKILL.md", "the frontmatter holds no < or >"
    if "metadata" not in keys:
        yield f"{rel}/SKILL.md", "no metadata: in the frontmatter, under which the build stamps the version"
    if (words := len(body.split())) >= SKILL_BODY_MAX:
        yield f"{rel}/SKILL.md", f"the body is {words} words: under {SKILL_BODY_MAX}"
    example = site.repo_root / skill.EXAMPLE
    for f in sorted(folder.rglob("*.md")):
        file = f"{rel}/{f.relative_to(folder).as_posix()}"
        text = f.read_text(encoding="utf-8")
        if SKILL_FENCE.search(text):
            yield file, "a skill types no feature file: it reads the live vocabulary and points at assets/example-project/"
        for linked, named in SKILL_LINK.findall(text):
            # a Markdown link is relative to its file, a named `references/` or `assets/` path to the skill's folder
            link = linked or named
            base = f.parent.relative_to(folder).as_posix() if linked else ""
            target = posixpath.normpath(posixpath.join(base, link.split("#")[0]))
            exists = (
                (example / target.removeprefix(skill.EXAMPLE_IN_SKILL).lstrip("/")).exists()
                if target == skill.EXAMPLE_IN_SKILL or target.startswith(skill.EXAMPLE_IN_SKILL + "/")
                else (folder / target).exists()
            )
            if not exists:
                yield file, f"{link} names no file of the skill"
        verbs = {t.split("_")[0] for t in tools}
        for word in sorted(set(SKILL_CODE.findall(text))):
            if word.split("_")[0] in verbs and word not in tools:
                yield file, f"`{word}` is no MCP tool of Sauron's"


def skill_zip(site: Site, out: Path, name: str) -> Iterator[Finding]:
    rel = out.relative_to(site.root).as_posix()
    with zipfile.ZipFile(out) as z:
        paths = z.namelist()
        if {p.split("/")[0] for p in paths} != {name}:
            yield rel, f"the zip unzips to one folder, {name}"
        if any(p.rsplit("/", 1)[-1].lower() == "readme.md" for p in paths):
            yield rel, "the zip holds no README.md"
        if f"{name}/SKILL.md" not in paths:
            yield rel, f"the zip has no {name}/SKILL.md"
            return
        stamped = re.search(r'(?m)^  version: "?([^"\n]+)"?$', z.read(f"{name}/SKILL.md").decode("utf-8"))
    package = site.repo_root / "cli" / "package.json"
    if package.is_file() and (not stamped or stamped.group(1) != skill.version(site.repo_root)):
        yield rel, f"metadata.version is {stamped.group(1) if stamped else 'missing'}, not cli/package.json's {skill.version(site.repo_root)}: run make docs/skill"


def r22(site: Site) -> Iterator[Finding]:
    """The skill of skill/<name>/: Anthropic's structure and frontmatter rules, files that exist, MCP tools the binary
    serves and no typed feature file; and its zip, when built: one folder, no README.md, the version of cli/package.json."""
    source = site.root / "skill"
    folders = sorted(f for f in source.iterdir() if f.is_dir() and any(g.is_file() for g in f.rglob("*"))) if source.is_dir() else []
    if not folders:
        return
    tools_file = site.repo_root / MCP_TOOLS
    if not tools_file.is_file():
        yield "skill", f"{MCP_TOOLS} does not exist: the skill's tool names are checked against it"
        tools: set[str] = set()
    else:
        tools = {t["name"] for t in json.loads(tools_file.read_text(encoding="utf-8"))}
    for folder in folders:
        yield from skill_source(site, folder, tools)
        out = site.root / "static" / "skills" / f"{folder.name}.zip"
        if out.is_file():
            yield from skill_zip(site, out, folder.name)


RULES: dict[str, Callable[..., Iterator[Finding]]] = {
    f"R{i}": rule
    for i, rule in enumerate((r1, r2, r3, r4, r5, r6, r7, r8, r9, r10, r11, r12, r13, r14, r15, r16, r17, r18, r19, r20, r21, r22), start=1)
}
COMPLETE_ONLY = ("R4",)  # features arrive after the requirements they list


def run(root: Path, only: list[str] | None = None, complete: bool = False) -> list[str]:
    site = load(root)
    lines = []
    for name, rule in RULES.items():
        if (only and name not in only) or (name in COMPLETE_ONLY and not complete):
            continue
        lines += [f"{name} {file}: {message}" for file, message in rule(site)]
    return lines


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Check docs/content, docs/diagrams and docs/skill against rules R1 to R22.")
    parser.add_argument("--only", help="comma-separated rules to run, e.g. R5,R6")
    parser.add_argument("--list-ids", action="store_true", help="print every defined ID, one per line, and exit")
    parser.add_argument("--complete", action="store_true", help=f"also run {', '.join(COMPLETE_ONLY)}: every requirement is delivered by a feature, control or ADR")
    args = parser.parse_args(argv)
    if args.list_ids:
        print("\n".join(i for i, _ in defined_ids(load(ROOT))))
        return 0
    only = [r.strip().upper() for r in args.only.split(",")] if args.only else None
    if only and (unknown := [r for r in only if r not in RULES]):
        parser.error(f"unknown rule {', '.join(unknown)}; rules are {', '.join(RULES)}")
    if only and not args.complete and (needs := [r for r in only if r in COMPLETE_ONLY]):
        parser.error(f"{', '.join(needs)} runs only with --complete")
    lines = run(ROOT, only, args.complete)
    if lines:
        print("\n".join(lines))
    return 1 if lines else 0


if __name__ == "__main__":
    sys.exit(main())
