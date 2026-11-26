#!/usr/bin/env python3
"""The docs checker: rules R1 to R17 of the plan, over content/ and diagrams/ (never the build output).

Prints "R<n> <file>: <message>" per violation and exits 1 on any; --list-ids prints every defined ID.
Python 3.11+, standard library only.
"""

from __future__ import annotations

import argparse
import datetime
import json
import posixpath
import re
import sys
import tomllib
from collections.abc import Callable, Iterator
from dataclasses import dataclass, field
from pathlib import Path
from urllib.parse import unquote

ROOT = Path(__file__).resolve().parent.parent  # docs/

KINDS = ("narrative", "requirement", "feature", "view", "adr", "threat", "control")
AUDIENCES = ("non-technical", "product-manager", "product-owner", "operator", "developer", "plugin-author", "security")
LEVELS = ("overview", "detail", "reference")
LISTINGS = ("requirements", "threats")
VIEWS = ("c1", "c2", "c3", "sequence", "state", "dfd")
TOP_KEYS = ("title", "description", "weight", "draft", "sort_by", "template", "slug", "render", "redirect_to", "taxonomies", "extra")
# the only keys of a section _index.md below the root (R13): a section is structure and renders nothing
SECTION_KEYS = ("title", "weight", "sort_by", "render", "redirect_to")
ADR_HEADINGS = ("Context", "Decision", "Alternatives considered", "Consequences")
MIN_BODY_WORDS = 20
SOURCE_EXTENSIONS = "go|proto|mod|puml|py|scss|html|toml|yaml|yml|json|md"
NO_LINKS_FROM = ("requirement", "narrative", "view")
# a link into the repository is kept only for these: the READMEs and CONSTITUTION files, and the contracts
LINKABLE_SUFFIXES = (".md", ".proto")
GO_FILE = re.compile(r"\b[A-Za-z0-9_]+\.go\b")
TEST_FUNCTION = re.compile(r"\bTest[A-Z][A-Za-z0-9_]*")
MAX_VIEW_ELEMENTS = 13

# the folder is the set of a non-functional requirement: a quality attribute or a constraint
QUALITY_ATTRIBUTES = "requirements/non-functional/quality-attributes"
CONSTRAINTS = "requirements/non-functional/constraints"
# ID scheme -> (kind of the page, directory under content/, digits of the number)
SCHEMES = {
    "REQ-F": ("requirement", "requirements/functional", 3),
    "FEAT": ("feature", "features", 2),
    "ADR": ("adr", "decisions", 4),
    "THR": ("threat", "security/threats", 3),
    "CTL": ("control", "security/controls", 3),
    **{f"NFR-{q}": ("requirement", QUALITY_ATTRIBUTES, 3) for q in ("SEC", "OBS", "REL", "PRF", "MNT")},
    **{f"NFR-{q}": ("requirement", CONSTRAINTS, 3) for q in ("PRT", "SUP")},
}
RECORD_ID = re.compile(rf"^({'|'.join(SCHEMES)})-(\d+)$")
REQUIREMENT_SCHEMES = "|".join(scheme for scheme, (kind, _, _) in SCHEMES.items() if kind == "requirement")
# <requirement ID>.<n>: group 1 is the requirement's ID, group 2 the number
CRITERION_ID = re.compile(rf"^((?:{REQUIREMENT_SCHEMES})-\d+)\.(\d+)$")
CRITERION_KEYS = ("id", "given", "when", "then")
NAME = r"[a-z0-9]+(?:\.[a-z0-9]+)*"
ELEMENT_ID = re.compile(rf"^(?:ctx|ctr|cmp\.(?:run|int|host|sdk))\.{NAME}$")
# the page that defines an element, by the prefix of its ID
ELEMENT_FILES = {
    "ctx": "architecture/context.md",
    "ctr": "architecture/containers/overview.md",
    "cmp.run": "architecture/containers/sauron-cli/running-a-book.md",
    "cmp.int": "architecture/containers/sauron-cli/executing-a-step.md",
    "cmp.host": "architecture/containers/sauron-cli/hosting-plugins.md",
    "cmp.sdk": "architecture/containers/sauron-plugin/serving-a-plugin-call.md",
}

FRONT = re.compile(r"\A\+\+\+\r?\n(.*?)\r?\n\+\+\+[ \t]*(?:\r?\n(.*))?\Z", re.S)
REF_CALL = re.compile(r"""<ref\s+id\s*=\s*["']([^"']+)["']""")
DIAGRAM_CALL = re.compile(r"""<diagram\s+src\s*=\s*["']([^"']+)["']""")
TAKEAWAYS = re.compile(r"\{%-?\s*<takeaways\s*>\s*-?%\}")
PLACEHOLDER = re.compile(r"\b(?:TODO|TBD)\b|\b[Ll]orem\b")
# fenced blocks and inline code quote identifiers (context.TODO), so R11 skips them
CODE = re.compile(r"(?ms)^[ \t]*(```|~~~).*?^[ \t]*\1|`[^`\n]*`")
# a Markdown link or image target that has no scheme and is not a Zola @/ link or an anchor
RELATIVE_LINK = re.compile(r"\]\((?![a-zA-Z][a-zA-Z0-9+.-]*:|@/|#)([^)\s]+)")
# static/ directories that make docs/vocabulary generates, so they may be absent when the checker runs
GENERATED_STATIC = ("vocabulary",)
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
    def is_section(self) -> bool:
        """A section _index.md below the root."""
        return self.is_index and self.path != "_index.md"

    @property
    def extra(self) -> dict:
        extra = self.fm.get("extra")
        return extra if isinstance(extra, dict) else {}

    @property
    def taxonomies(self) -> dict:
        taxonomies = self.fm.get("taxonomies")
        return taxonomies if isinstance(taxonomies, dict) else {}

    @property
    def kind(self) -> str:
        kind = self.extra.get("kind")
        return kind if isinstance(kind, str) else ""

    @property
    def criteria(self) -> list[dict]:
        criteria = self.extra.get("criteria")
        return [c for c in criteria if isinstance(c, dict)] if isinstance(criteria, list) else []

    def text_fields(self) -> list[str]:
        """The title, the lead, the body and the sentences of the criteria."""
        sentences = [c[k] for c in self.criteria for k in CRITERION_KEYS[1:] if isinstance(c.get(k), str)]
        return [v for v in (self.fm.get("title"), self.fm.get("description"), self.body) if isinstance(v, str)] + sentences


@dataclass
class Site:
    root: Path
    pages: list[Page]
    model: str | None  # diagrams/model.puml, comments stripped
    views: dict[str, str]  # diagrams/<view>.puml by name, comments stripped
    repository: str  # [extra] github of config.toml
    product_version: str | None = None  # [extra] product_version of config.toml
    svgs: list[str] = field(default_factory=list)  # static/diagrams/*.svg by name
    static_dirs: set[str] = field(default_factory=set)  # the top-level directories of static/

    @property
    def repo_root(self) -> Path:
        return self.root.parent

    def by_kind(self, kind: str) -> list[Page]:
        return [p for p in self.pages if p.kind == kind and not p.is_index]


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
    extra = tomllib.loads(config.read_text(encoding="utf-8")).get("extra", {}) if config.is_file() else {}
    repository = str(extra.get("github", ""))
    version = extra.get("product_version")
    static = root / "static"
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
        product_version=str(version) if version is not None else None,
        svgs=sorted(p.stem for p in (static / "diagrams").glob("*.svg")),
        static_dirs={p.name for p in static.iterdir() if p.is_dir()} if static.is_dir() else set(),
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


def defined_ids(site: Site) -> list[tuple[str, str]]:
    """Every (ID, file) a page defines: records by extra.id, criteria by [[extra.criteria]], elements by the view
    page's tables."""
    found = []
    for p in site.pages:
        if p.is_index:
            continue
        if isinstance(p.extra.get("id"), str):
            found.append((p.extra["id"], p.file))
        found += [(c["id"], p.file) for c in p.criteria if isinstance(c.get("id"), str)]
        found += [(e["id"], p.file) for e in elements_of(p) if isinstance(e.get("id"), str)]
    return found


# --- R1: front matter --------------------------------------------------------------------------


def one_of(*values: str) -> Callable[[object], str | None]:
    return lambda v: None if v in values else f"must be one of {', '.join(values)}"


def text(v: object) -> str | None:
    return None if isinstance(v, str) and v.strip() else "must be a non-empty string"


def flag(v: object) -> str | None:
    return None if isinstance(v, bool) else "must be true or false"


def strings(v: object) -> str | None:
    ok = isinstance(v, str) or (isinstance(v, list) and all(isinstance(i, str) for i in v))
    return None if ok else "must be a string or a list of strings"


def anything(v: object) -> str | None:
    return None


def string_list(v: object) -> str | None:
    ok = isinstance(v, list) and all(isinstance(i, str) for i in v)
    return None if ok else "must be a list of criterion IDs"


def stride(v: object) -> str | None:
    letters = [v] if isinstance(v, str) else v
    ok = isinstance(letters, list) and letters and all(i in tuple("STRIDE") for i in letters)
    return None if ok else "must be S, T, R, I, D or E, or a list of them"


# kind -> (required extra keys, optional extra keys), each with a validator. The ADR keys status, date
# and dated_by are validated by R5, which owns them.
SPECS: dict[str, tuple[dict, dict]] = {
    "narrative": ({}, {}),
    "requirement": (
        {
            "id": text,
            "area": text,
            "priority": one_of("must", "should", "could", "unset"),
            "criteria": anything,  # R16 owns the criteria
        },
        {},
    ),
    "feature": ({"id": text}, {"acceptance": string_list}),  # R3 resolves the criteria it lists
    "view": ({"view": one_of(*VIEWS), "diagram": text}, {"elements": anything}),
    "adr": (
        {"id": text},
        {"status": anything, "date": anything, "dated_by": anything, "supersedes": strings, "rules": strings},
    ),
    "threat": (
        {
            "id": text,
            "boundary": one_of("TB-1", "TB-2", "TB-3", "TB-4", "TB-5"),
            "stride": stride,
            "status": one_of("mitigated", "partially-mitigated", "accepted-gap"),
        },
        {"likelihood": one_of("low", "medium", "high"), "impact": one_of("low", "medium", "high")},
    ),
    "control": ({"id": text, "status": one_of("implemented", "partial")}, {}),
}
# kind -> {taxonomy: required (1+)}; the written side of each link
TAXONOMIES = {
    "feature": {"requirements": True, "elements": True},
    "adr": {"requirements": False, "elements": True},
    "threat": {"elements": True},
    "control": {"threats": True, "requirements": False, "elements": True},
}
ELEMENT_REQUIRED = ("id", "name", "type", "role")
ELEMENT_OPTIONAL = ("details", "source", "page")
# keys an element no longer has, with what replaces them
ELEMENT_REFUSED = {
    "does": "it is 'role' now",
    "technology": "the technology is the first words of 'details'",
}


def r1(site: Site) -> Iterator[Finding]:
    for p in site.pages:
        if p.error:
            yield p.file, p.error
            continue
        yield from front_matter(site, p)


def front_matter(site: Site, p: Page) -> Iterator[Finding]:
    fm, f = p.fm, p.file
    if p.is_section:
        if text(fm.get("title")):
            yield f, "title must be a non-empty string"
        if "weight" in fm and (not isinstance(fm["weight"], int) or isinstance(fm["weight"], bool)):
            yield f, "weight must be an integer"
        return  # R13 owns the keys of a section _index.md
    for key in fm:
        if key not in TOP_KEYS:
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
    for key in ("render", "redirect_to"):
        if key in fm:
            yield f, f"{key} is only allowed in a section _index.md"
    if p.is_index:
        if "sort_by" in fm and fm["sort_by"] != "weight":
            yield f, "sort_by must be \"weight\""
        if "template" in fm and text(fm["template"]):
            yield f, "template must be a non-empty string"
    else:
        for key in ("sort_by", "template"):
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
    if "level" in extra and extra["level"] not in LEVELS:
        yield f, f"level must be one of {', '.join(LEVELS)}"
    kind = extra.get("kind")
    if kind not in KINDS:
        yield f, f"kind must be one of {', '.join(KINDS)}"
        return
    if p.is_index and kind != "narrative":
        yield f, "a section _index.md is kind \"narrative\""
    required, optional = SPECS[kind]
    allowed = {"kind", "audience", "level", *required, *optional}
    if kind == "narrative":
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
    yield from taxonomies(p, kind)
    if kind == "feature":
        slug = fm.get("slug")
        if not (isinstance(slug, str) and re.fullmatch(r"[a-z0-9]+(-[a-z0-9]+)*", slug)):
            yield f, "slug is required for a feature: lowercase words joined by hyphens"
    elif "slug" in fm:
        yield f, "slug is only allowed on a feature"
    if kind == "view":
        yield from view_elements(site, p)


def taxonomies(p: Page, kind: str) -> Iterator[Finding]:
    allowed = TAXONOMIES.get(kind, {})
    if kind in NO_LINKS_FROM and "taxonomies" in p.fm:
        yield p.file, f"a {kind} page writes no links: remove [taxonomies]"
        return
    if "taxonomies" in p.fm and not isinstance(p.fm["taxonomies"], dict):
        yield p.file, "[taxonomies] must be a table"
        return
    for name, values in p.taxonomies.items():
        if name not in allowed:
            yield p.file, f"taxonomy '{name}' is not allowed for kind {kind}"
        elif not (isinstance(values, list) and all(isinstance(v, str) for v in values)):
            yield p.file, f"taxonomy '{name}' must be a list of IDs"
    for name, mandatory in allowed.items():
        if mandatory and not p.taxonomies.get(name):
            yield p.file, f"taxonomy '{name}' needs 1+ IDs for kind {kind}"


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
    views = {q.path for q in site.pages if q.kind == "view"}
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
        if isinstance(e.get("page"), str) and e["page"] not in views:
            yield p.file, f"element {label}: page {e['page']} is not a view page under content/"


# --- R2: IDs -----------------------------------------------------------------------------------


def expected_file(element_id: str) -> tuple[str, str] | None:
    """The (kind, file under content/) that must define a well-formed ID, or None. A criterion is defined by its
    requirement's page."""
    if match := CRITERION_ID.match(element_id):
        return expected_file(match.group(1))
    if match := RECORD_ID.match(element_id):
        kind, directory, _ = SCHEMES[match.group(1)]
        return kind, f"{directory}/{element_id.lower()}.md"
    if ELEMENT_ID.match(element_id):
        parts = element_id.split(".")
        return "view", ELEMENT_FILES[".".join(parts[:2] if parts[0] == "cmp" else parts[:1])]
    return None


def r2(site: Site) -> Iterator[Finding]:
    """IDs (criteria included) are unique, well-formed and defined where their scheme says. A gap in the numbers is
    allowed: a removed record or criterion leaves one, and an ID is never reused."""
    pages = {p.file: p for p in site.pages}
    seen: dict[str, str] = {}
    for element_id, file in defined_ids(site):
        if element_id in seen:
            yield file, f"{element_id} is already defined in {seen[element_id]}"
            continue
        seen[element_id] = file
        expected = expected_file(element_id)
        if expected is None:
            yield file, f"{element_id} matches no ID scheme"
            continue
        kind, path = expected
        if pages[file].kind != kind:
            yield file, f"{element_id} belongs to a {kind} page"
        if file != f"content/{path}":
            yield file, f"{element_id} must be defined in content/{path}"
        record = criterion.group(1) if (criterion := CRITERION_ID.match(element_id)) else element_id
        if match := RECORD_ID.match(record):
            scheme, number = match.groups()
            if len(number) != SCHEMES[scheme][2]:
                yield file, f"{element_id} needs a {SCHEMES[scheme][2]}-digit number"


# --- R3: references ----------------------------------------------------------------------------

TAXONOMY_PREFIX = {"requirements": ("REQ-F-", "NFR-"), "threats": ("THR-",), "elements": ("ctx.", "ctr.", "cmp.")}


def r3(site: Site) -> Iterator[Finding]:
    """Every ID a page names is defined. The requirements taxonomy takes requirement IDs, never a criterion's; a
    feature's acceptance lists criteria of the requirements it lists."""
    known = {i for i, _ in defined_ids(site)}
    for p in site.pages:
        for name, values in p.taxonomies.items():
            for value in as_list(values):
                if name in TAXONOMY_PREFIX and not value.startswith(TAXONOMY_PREFIX[name]):
                    yield p.file, f"taxonomy '{name}': {value} is not a {name} ID"
                elif name == "requirements" and CRITERION_ID.match(value):
                    yield p.file, f"taxonomy '{name}': {value} is a criterion, not a requirement ID"
                elif value not in known:
                    yield p.file, f"taxonomy '{name}': {value} is not defined by any page"
        if p.kind == "feature":
            yield from acceptance(p, known)
        for value in as_list(p.extra.get("supersedes")):
            if value not in known:
                yield p.file, f"supersedes: {value} is not defined by any page"
        for value in REF_CALL.findall(p.body):
            if value not in known:
                yield p.file, f"<ref id=\"{value}\" />: no page defines {value}"


def acceptance(p: Page, known: set[str]) -> Iterator[Finding]:
    listed = set(as_list(p.taxonomies.get("requirements")))
    for value in as_list(p.extra.get("acceptance")):
        if not (match := CRITERION_ID.match(value)):
            yield p.file, f"acceptance: {value} is not a criterion ID"
        elif value not in known:
            yield p.file, f"acceptance: {value} is not defined by any page"
        elif match.group(1) not in listed:
            yield p.file, f"acceptance: {value} is a criterion of {match.group(1)}, which this feature does not list"


# --- R4: requirements are delivered (only under --complete: features arrive after the requirements) ---


def linked(pages: list[Page]) -> set[str]:
    return {i for p in pages for i in as_list(p.taxonomies.get("requirements"))}


def r4(site: Site) -> Iterator[Finding]:
    by_feature = linked(site.by_kind("feature"))
    by_any = by_feature | linked(site.by_kind("control")) | linked(site.by_kind("adr"))
    for p in site.by_kind("requirement"):
        req_id = p.extra.get("id")
        if not isinstance(req_id, str):
            continue
        if req_id.startswith("REQ-F-") and req_id not in by_feature:
            yield p.file, f"{req_id} is not in the requirements of any feature"
        elif req_id.startswith("NFR-") and req_id not in by_any:
            yield p.file, f"{req_id} is not in the requirements of any feature, control or ADR"


# --- R5: ADRs ----------------------------------------------------------------------------------

ADR_STATUS = ("proposed", "accepted", "deprecated", "superseded")


def valid_date(v: object) -> bool:
    if isinstance(v, datetime.date):
        return True
    try:
        return isinstance(v, str) and bool(re.fullmatch(r"\d{4}-\d{2}-\d{2}", v)) and bool(datetime.date.fromisoformat(v))
    except ValueError:
        return False


def headed_sections(body: str) -> dict[str, str]:
    """The text under each level-2 heading of a body, up to the next level-2 heading; fenced blocks hold no heading."""
    found: dict[str, list[str]] = {}
    current, fenced = None, False
    for line in body.splitlines():
        if line.lstrip().startswith(("```", "~~~")):
            fenced = not fenced
        elif not fenced and (match := re.match(r"##[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$", line)):
            current = match.group(1).strip()
            found.setdefault(current, [])
            continue
        if current is not None:
            found[current].append(line)
    return {heading: "\n".join(lines).strip() for heading, lines in found.items()}


def r5(site: Site) -> Iterator[Finding]:
    adrs = site.by_kind("adr")
    replaced = {i for p in adrs for i in as_list(p.extra.get("supersedes"))}
    for p in adrs:
        e = p.extra
        if p.fm.get("draft") is not True:
            sections = headed_sections(p.body)
            for heading in ADR_HEADINGS:
                if not body_words(sections.get(heading, "")):
                    yield p.file, f"no text under '## {heading}' (a page that is not a draft has all four ADR headings filled)"
        if e.get("status") not in ADR_STATUS:
            yield p.file, f"status must be one of {', '.join(ADR_STATUS)}"
        if not valid_date(e.get("date")):
            yield p.file, "date must be a date (YYYY-MM-DD)"
        if e.get("dated_by") not in ("commit", "writing"):
            yield p.file, "dated_by must be \"commit\" or \"writing\""
        if e.get("status") == "superseded" and e.get("id") not in replaced:
            yield p.file, f"{e.get('id')} is superseded but no ADR names it in supersedes"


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
    mitigated = {t for p in site.by_kind("control") for t in as_list(p.taxonomies.get("threats"))}
    gaps = next((p for p in site.pages if p.path == "security/known-gaps.md"), None)
    for p in site.by_kind("threat"):
        threat = p.extra.get("id")
        if not isinstance(threat, str) or threat in mitigated:
            continue
        if p.extra.get("status") != "accepted-gap":
            yield p.file, f"{threat} is in the threats of no control and is not an accepted-gap"
        elif gaps is None or threat not in gaps.body:
            yield p.file, f"{threat} is an accepted-gap that content/security/known-gaps.md does not reference"


# --- R8: lead, audience, level, takeaways (a view has none: R17) ------------------------------------------------------


def r8(site: Site) -> Iterator[Finding]:
    for p in site.pages:
        if p.error or p.is_section or not p.extra:
            continue
        if not (isinstance(p.fm.get("description"), str) and p.fm["description"].strip()):
            yield p.file, "no lead: description is empty"
        if not p.extra.get("audience"):
            yield p.file, "no audience"
        level = p.extra.get("level")
        if not level:
            yield p.file, "no level"
        elif level != "reference" and p.kind in ("narrative", "feature") and not TAKEAWAYS.search(p.body):
            yield p.file, "no takeaways block (needed on a narrative or feature page above level reference)"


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


def slug(heading: str) -> str:
    plain = re.sub(r"\[([^\]]*)\]\([^)]*\)", r"\1", heading)
    return re.sub(r"[^\w\- ]", "", plain.lower()).replace(" ", "-")


def anchors(path: Path) -> set[str]:
    """The anchors GitHub gives the headings of a Markdown file, repeated ones suffixed -1, -2."""
    counts: dict[str, int] = {}
    found, fenced = set(), False
    for line in path.read_text(encoding="utf-8").splitlines():
        if line.lstrip().startswith(("```", "~~~")):
            fenced = not fenced
        elif not fenced and (match := re.match(r"#{1,6}\s+(.*?)(?:\s+#+)?\s*$", line)):
            s = slug(match.group(1))
            found.add(s if s not in counts else f"{s}-{counts[s]}")
            counts[s] = counts.get(s, 0) + 1
    return found


def repo_refs(p: Page, repository: str) -> Iterator[str]:
    """Every repository-relative reference of a page, with its optional #anchor."""
    yield from as_list(p.extra.get("rules"))
    for e in elements_of(p):
        if isinstance(e.get("source"), str):
            yield e["source"]
    if repository:
        # GitHub matches the owner and repository in any case; the path after main is exact
        for match in re.finditer(re.escape(repository) + r"/(?:blob|tree)/main/([^\s)\]>\"'`]+)", p.body, re.I):
            yield match.group(1).rstrip(".,;:")


def url_of(p: Page) -> str:
    """The page's URL path under base_url, without slashes at either end."""
    parts = p.path.removesuffix(".md").split("/")
    if parts[-1] == "_index":
        parts.pop()
    elif isinstance(p.fm.get("slug"), str):
        parts[-1] = p.fm["slug"]
    return "/".join(parts)


def relative_links(site: Site, p: Page) -> Iterator[str]:
    """The relative links of a body that do not resolve to a file of static/: neither Zola nor R10 checks them."""
    for link in RELATIVE_LINK.findall(CODE.sub("", p.body)):
        path = link.split("#")[0].split("?")[0]
        resolved = posixpath.normpath(posixpath.join(url_of(p), path)) if not link.startswith("/") else ".."
        top = resolved.split("/")[0]
        if top == ".." or top not in site.static_dirs | set(GENERATED_STATIC):
            yield link


def r10(site: Site) -> Iterator[Finding]:
    package = site.repo_root / "cli" / "package.json"
    if site.product_version is not None and package.is_file():
        version = str(json.loads(package.read_text(encoding="utf-8")).get("version"))
        if site.product_version != version:
            yield "config.toml", f"product_version {site.product_version} is not cli/package.json's version {version}"
    cache: dict[Path, set[str]] = {}
    for p in site.pages:
        for link in relative_links(site, p):
            yield p.file, (
                f"relative link {link} is not a file of static/: link a page with @/ and a repository file "
                f"with {site.repository or '<repository>'}/blob/main/<path>"
            )
        for ref in repo_refs(p, site.repository):
            path, _, anchor = ref.partition("#")
            if not path or path.startswith(("/", "http:", "https:")):
                yield p.file, f"{ref} must be a path relative to the repository root"
                continue
            target = site.repo_root / path
            if not target.exists():
                yield p.file, f"{path} does not exist in the repository"
            elif anchor and target.is_file() and target.suffix == ".md":
                if target not in cache:
                    cache[target] = anchors(target)
                if unquote(anchor) not in cache[target]:
                    yield p.file, f"{path} has no heading with the anchor #{anchor}"


# --- R11: no placeholders ----------------------------------------------------------------------

# what a release never says (V1) and a callout kind that is gone (V6)
RETIRED = re.compile(r"reverse-engineered|not yet reviewed|<callout\s+kind\s*=\s*[\"']inferred[\"']", re.I)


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
        if not p.path.startswith("extend/"):
            for fence in FENCE.finditer(p.body):
                if language := SOURCE_LANGUAGES.get(fence_language(fence.group(2))):
                    yield p.file, f"a fenced {language} block is only allowed under content/extend/"
                    break


# --- R13: a section is structure only (V2) -----------------------------------------------------


def r13(site: Site) -> Iterator[Finding]:
    """Every section is ordinary, the two that share their URL with a container page included; K17b holds that exception
    to those two."""
    for p in site.pages:
        if not p.is_section or p.error:
            continue
        keys = ", ".join(SECTION_KEYS)
        for key in SECTION_KEYS:
            if key not in p.fm:
                yield p.file, f"'{key}' is missing: a section _index.md has exactly {keys}"
        for key in p.fm:
            if key not in SECTION_KEYS:
                yield p.file, f"'{key}' is not allowed in a section _index.md: it has exactly {keys}"
        if "render" in p.fm and p.fm["render"] is not False:
            yield p.file, "render must be false, so that no page is written at the section's URL"
        if "redirect_to" in p.fm and text(p.fm["redirect_to"]):
            yield p.file, "redirect_to must name the section's first page"
        if "sort_by" in p.fm and p.fm["sort_by"] != "weight":
            yield p.file, 'sort_by must be "weight"'
        if p.body.strip():
            yield p.file, "a section _index.md must have no body: it is structure only"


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
    for p in site.pages:
        if p.error or p.is_section or p.fm.get("draft") is True:
            continue
        words = body_words(p.body)
        if words < MIN_BODY_WORDS:
            yield p.file, f"the body has {words} words outside headings and component tags, at least {MIN_BODY_WORDS} are needed (or draft = true)"


# --- R15: no pointers to code (S1) ---------------------------------------------------------------


def prose_strings(p: Page) -> Iterator[str]:
    """The text a reader sees: title, description, body and the front matter strings that are text (not paths)."""
    yield from (v for v in (p.fm.get("title"), p.fm.get("description"), p.body) if isinstance(v, str))
    for key, value in p.extra.items():
        if key not in ("rules", "elements"):
            yield from front_matter_strings(value)
    for e in elements_of(p):
        for key, value in e.items():
            if key not in ("source", "page"):
                yield from front_matter_strings(value)


def r15(site: Site) -> Iterator[Finding]:
    """A link into the repository is kept only for a .md or .proto file; outside fenced blocks and content/extend/
    a page names no Go file and no test function."""
    for p in site.pages:
        for ref in repo_refs(p, site.repository):
            path = ref.partition("#")[0]
            if not path.endswith(LINKABLE_SUFFIXES):
                yield p.file, f"{ref} points at code: link only .md and .proto files of the repository"
        if p.path.startswith("extend/"):
            continue
        for chunk in prose_strings(p):
            open_text = FENCE.sub("", chunk)
            if match := GO_FILE.search(open_text) or TEST_FUNCTION.search(open_text):
                yield p.file, f"'{match.group(0)}' names code: name the component or the type, never a Go file or a test function"
                break


# --- R16: acceptance criteria (S4) -------------------------------------------------------------


def r16(site: Site) -> Iterator[Finding]:
    """A requirement has 1+ [[extra.criteria]] tables with exactly id, given, when and then, id first, each a non-empty
    string; each id is the requirement's ID and a number, above the previous criterion's (a gap is allowed)."""
    for p in site.by_kind("requirement"):
        requirement = p.extra.get("id")
        if not isinstance(requirement, str):
            continue  # R1 reports it
        criteria = p.extra.get("criteria")
        if not isinstance(criteria, list) or not criteria:
            yield p.file, "needs 1+ [[extra.criteria]] tables"
            continue
        if not all(isinstance(c, dict) for c in criteria):
            yield p.file, "extra.criteria must be an array of tables"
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


RULES: dict[str, Callable[..., Iterator[Finding]]] = {
    f"R{i}": rule
    for i, rule in enumerate((r1, r2, r3, r4, r5, r6, r7, r8, r9, r10, r11, r12, r13, r14, r15, r16, r17), start=1)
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
    parser = argparse.ArgumentParser(description="Check docs/content and docs/diagrams against rules R1 to R17.")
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
