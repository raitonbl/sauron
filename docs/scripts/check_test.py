"""Tests of check.py: a small valid tree is built in a temporary directory, and each case breaks it in one
way and asserts that the rule fires (and that the valid tree passes every rule)."""

import contextlib
import io
import sys
import tempfile
import unittest
import zipfile
from pathlib import Path
from unittest import mock

sys.dont_write_bytecode = True  # keeps __pycache__ out of the tree
sys.path.insert(0, str(Path(__file__).resolve().parent))
import check  # noqa: E402
import skill  # noqa: E402

LEAD = 'description = "A lead sentence long enough to satisfy the schema."'
SITE = "https://example.github.io/sauron"
REPO = "https://github.com/raitonbl/sauron/blob/main/"
RECORD_LEAD = "The record says what it decides or requires in one paragraph of plain words."


# 28 words: a page needs 20 outside headings and component tags (R14)
PROSE = (
    "This page says what the tool does, for whom and why, in plain sentences that a reader can follow "
    "without opening any other page of the site first.\n"
)


def page(extra: str, top: str = "", body: str = "", weight: bool = True) -> str:
    return f'+++\ntitle = "A title"\n{LEAD}\n{"weight = 1" if weight else ""}\n{top}\n[extra]\n{extra}\n+++\n{body}'


def page_of(kind: str = "concept", body: str = PROSE, extra: str = "", top: str = "") -> str:
    """A page of kind concept, task, tutorial or reference: no keys of its own but the optional listing."""
    return page(f'kind = "{kind}"\naudience = ["developer"]\n{extra}', top=top, body=body)


def record(kind: str, extra: str, top: str = "", body: str = PROSE) -> str:
    """A page of any kind but concept, task, tutorial and reference; a record page's extra holds its [[extra.records]] tables."""
    return page(f'kind = "{kind}"\naudience = ["developer"]\n{extra}', top, body)


CARD_LEAD = "A description of the section long enough for its card."
SECTION_TOP = 'sort_by = "weight"\ntemplate = "docs.html"'


def card(title: str, root: bool = True) -> str:
    """A card section _index.md: exactly its keys, no body; a collection root also names the page template."""
    page_template = 'page_template = "doc-page.html"\n' if root else ""
    return f'+++\ntitle = "{title}"\ndescription = "{CARD_LEAD}"\nweight = 1\nsort_by = "weight"\ntemplate = "docs.html"\n{page_template}+++\n'


ROOT = (
    '+++\ntitle = "Sauron"\n' + LEAD + '\nsort_by = "weight"\n\n[extra.devlab.home]\nblocks = [\n  { type = "hero" },\n'
    '  { type = "features", items = [\n    { title = "Reference", description = "Run it.", path = "@/reference/commands.md" },\n  ] },\n]\n+++\n'
)


def record_section(record_id: str, title: str = "A record", lead: str = RECORD_LEAD, text: str = PROSE) -> str:
    """`## <title> {#<id>}`, the lead, then text; an ADR's text is its four headings."""
    return f"## {title} {{#{record_id.lower()}}}\n\n{lead}\n\n{text}\n"


ADR_TEXT = "".join(f"### {h}\n\n{PROSE}\n" for h in check.ADR_HEADINGS)
TAKEAWAYS_OPEN = '{% <devlab.callout type="tip" title="Takeaways"> %}'
NOTE_OPEN = '{% <devlab.callout type="info" title="Note"> %}'
TAKEAWAYS = f"{TAKEAWAYS_OPEN}\n- one point\n{{% </devlab.callout> %}}\n"
ELEMENTS = (
    '[[extra.elements]]\nid = "ctx.operator"\nname = "Operator"\ntype = "Person"\nrole = "Runs scenarios"\n'
    '[[extra.elements]]\nid = "ctx.sauron"\nname = "Sauron"\ntype = "System"\nrole = "Tests"\n'
    'details = "Go, one binary."\n'
)
CLI_WORKFLOWS = "content/concepts/architecture/sauron-cli"
REQUIREMENTS = "content/specification/requirements"
FUNCTIONAL = f"{REQUIREMENTS}/functional.md"
QUALITY_ATTRIBUTES = f"{REQUIREMENTS}/quality-attributes.md"
CONSTRAINTS = f"{REQUIREMENTS}/constraints.md"
SECURITY = "content/specification/security"
THREATS = f"{SECURITY}/threats.md"
CONTROLS = f"{SECURITY}/controls.md"
KNOWN_GAPS = f"{SECURITY}/known-gaps.md"
REPORTING = f"{SECURITY}/reporting.md"
PLUGIN_CONTRACT = "content/reference/plugin-contract.md"
PLUGIN_SDK = "content/reference/plugin-sdk.md"
ADVISORY = "https://github.com/raitonbl/sauron/security/advisories/new"
SYSTEM_DECISIONS = "content/specification/decisions/_index.md"
DESIGN_DECISIONS = "content/specification/decisions/sauron-cli.md"
FEATURE = "content/specification/features.md"
VIEW = "content/concepts/architecture/system-context.md"
MARK = "See [the commands]"  # the sentence that closes the view page: the tests splice around it


def criteria(requirement_id: str, *numbers: int) -> str:
    return "".join(
        f'[[extra.records.criteria]]\nid = "{requirement_id}.{n}"\ngiven = "a feature file whose scenario passes"\n'
        'when = "`sauron run` ends"\nthen = "it exits zero"\n'
        for n in numbers
    )


def requirement_record(rid: str, area: str, *numbers: int, priority: str = "unset") -> str:
    return f'[[extra.records]]\nid = "{rid}"\narea = "{area}"\npriority = "{priority}"\n{criteria(rid, *numbers)}'


def requirement_page(rid: str, area: str, *numbers: int, priority: str = "unset", top: str = "") -> str:
    return record(
        "requirement",
        requirement_record(rid, area, *numbers, priority=priority),
        top=top,
        body=PROSE + record_section(rid, text="Why it is a requirement, in plain words and a few of them more.\n"),
    )


def adr_record(adr_id: str, elements: str = '["ctx.sauron"]', extra: str = "") -> str:
    return (
        f'[[extra.records]]\nid = "{adr_id}"\nstatus = "accepted"\ndate = 2026-01-11\n'
        f'requirements = ["REQ-F-001"]\nelements = {elements}\n{extra}'
    )


def adr_page(*adrs: str, elements: str = '["ctx.sauron"]', first_extra: str = "", top: str = "") -> str:
    """ADR pages of the given IDs; the first record has first_extra (more keys), the others none."""
    records = "".join(adr_record(a, elements, first_extra if n == 0 else "") for n, a in enumerate(adrs))
    return record("adr", records, top=top, body=PROSE + "".join(record_section(a, text=ADR_TEXT) for a in adrs))


def threat_record(tid: str, boundary: str, stride: str, status: str, extra: str = "") -> str:
    return (
        f'[[extra.records]]\nid = "{tid}"\nboundary = "{boundary}"\nstride = {stride}\n{extra}status = "{status}"\n'
        'elements = ["ctx.sauron"]\n'
    )


def threat_page(first: str = "THR-001", second: str = "THR-002") -> str:
    records = (
        threat_record(first, "TB-1", '["T", "I"]', "mitigated", 'likelihood = "low"\nimpact = "high"\n')
        + threat_record(second, "TB-5", '"I"', "accepted-gap")
    )
    return record("threat", records, body=PROSE + record_section(first) + record_section(second))


CONTROL = (
    '[[extra.records]]\nid = "CTL-001"\nstatus = "implemented"\nthreats = ["THR-001"]\nelements = ["ctx.sauron"]\n'
)
ALL_REQUIREMENTS = '["REQ-F-001", "NFR-SEC-001", "NFR-PRT-001"]'


def feature_record(fid: str = "FEAT-01") -> str:
    return (
        f'[[extra.records]]\nid = "{fid}"\nacceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]\n'
        f'requirements = {ALL_REQUIREMENTS}\nelements = ["ctx.operator"]\n'
    )


FEATURE_TEXT = PROSE + TAKEAWAYS + 'See {{ <ref id="ADR-0001" /> }} and {{ <ref id="ctx.sauron" /> }}.\n'


def feature_page(*features: str, top: str = "") -> str:
    """The Features page: one record, one `## <title> {#feat-nn}` section with a takeaways callout, per feature."""
    features = features or ("FEAT-01",)
    return record(
        "feature",
        "".join(feature_record(f) for f in features),
        top=top,
        body=PROSE + "".join(record_section(f, text=FEATURE_TEXT) for f in features),
    )


# A tree that passes every rule, including R4 of --complete.
COLLECTIONS = ("concepts", "reference", "specification")
NAVIGATION = ", ".join(f'{{ collection = "{c}" }}' for c in COLLECTIONS)
CONFIG = (
    f'base_url = "{SITE}"\n[extra]\ngithub = "https://github.com/raitonbl/sauron"\n'
    '[extra.devlab.footer]\nnote = "Sauron 1.0.0"\n'
    f'[extra.devlab.navigation]\nlinks = [{{ name = "Home", path = "/" }}, {NAVIGATION}]\n'
    + "".join(f'[extra.devlab.collections.{c}]\nsection = "{c}/_index.md"\n' for c in COLLECTIONS)
)
EMPTY_NAVIGATION = '[extra.devlab.navigation]\nlinks = [{ name = "Home", path = "/" }]\n'
SITE_STYLES = (
    "// the copies\n"
    "@mixin app-dark { --bg: #0e0d0b; }\n"
    "@mixin app-light { --bg: #f6f5f2; }\n"
    '@mixin app-base { --font-mono: "JetBrains Mono", ui-monospace, monospace; }\n'
)
APP_TOKENS = (
    "/* Colours measured from the boards. */\n"
    ':root,\n[data-theme="dark"] {\n  color-scheme: dark;\n  --bg: #0e0d0b;\n  --surface: #17140f;\n}\n'
    '[data-theme="light"] {\n  color-scheme: light;\n  --bg: #f6f5f2;\n  --surface: #ffffff;\n}\n'
    ':root {\n  --font-mono: "JetBrains Mono", ui-monospace, monospace;\n}\n'
)
GLOSSARY = "data/glossary.toml"
GLOSSARY_TERMS = (
    '[[terms]]\nid = "collection"\nterm = "Collection"\nshort = "A directory of feature files."\n'
    'page = "@/specification/requirements/functional.md#req-f-001"\n'
    '[[terms]]\nid = "step"\nterm = "Step"\nshort = "One sentence of a scenario."\n'
)
SKILL_DIR = f"skill/{skill.NAME}"
SKILL_MD = f"{SKILL_DIR}/SKILL.md"
SKILL_GUIDE = f"{SKILL_DIR}/references/guide.md"
SKILL_FRONT = (
    f"---\nname: {skill.NAME}\ndescription: Does one thing. Use when asked for it. Do not use for anything else.\n"
    "metadata:\n  mcp-server: sauron\n---\n"
)
VALID = {
    "config.toml": CONFIG,
    SKILL_MD: SKILL_FRONT + "# Skill\n\nCall `get_info`, then follow [the guide](references/guide.md).\n",
    SKILL_GUIDE: f"# Guide\n\nCopy `assets/example-project/index.yaml`, list with `list_projects`; see [Overview]({SITE}/concepts/overview/).\n",
    f"../{check.MCP_TOOLS}": '[{"name": "get_info"}, {"name": "list_projects"}]\n',
    f"../{skill.EXAMPLE}/index.yaml": "kind: Project\n",
    GLOSSARY: GLOSSARY_TERMS,
    "sass/site.scss": SITE_STYLES,
    "../webapp/src/styles/tokens.css": APP_TOKENS,
    "../cli/package.json": '{\n  "name": "sauron",\n  "version": "1.0.0"\n}\n',
    "../README.md": "# Title\n\n## Some heading\n\n```\n# not a heading\n```\n\n## Some heading\n\n"
    f"The [functional requirements]({SITE}/specification/requirements/functional/#req-f-001) are on the site.\n",
    "content/_index.md": ROOT,
    "content/concepts/overview.md": page_of(body=PROSE + "- one point\n"),
    FEATURE: feature_page(),
    f"{REQUIREMENTS}/_index.md": page_of("reference", extra='listing = "requirements"', top=SECTION_TOP),
    FUNCTIONAL: requirement_page("REQ-F-001", "report", 1, 2, priority="must"),
    QUALITY_ATTRIBUTES: requirement_page("NFR-SEC-001", "secrets", 1),
    CONSTRAINTS: requirement_page("NFR-PRT-001", "platforms", 1),
    "content/reference/_index.md": card("Reference"),
    "content/reference/commands.md": page_of(body=PROSE + "[A page](../../diagrams/c1-context.svg).\n"),
    PLUGIN_CONTRACT: page_of(body=PROSE + f"The [contract]({REPO}plugin-sdk/extension.proto) is the wire.\n"),
    "../plugin-sdk/extension.proto": 'syntax = "proto3";\n',
    "static/diagrams/c1-context.svg": "<svg/>\n",
    "content/concepts/_index.md": card("Concepts"),
    "content/concepts/architecture/_index.md": card("Architecture", root=False),
    "content/specification/_index.md": card("Specification"),
    SYSTEM_DECISIONS: adr_page("ADR-0001", top=SECTION_TOP),
    f"{CLI_WORKFLOWS}/_index.md": record("view", 'view = "c2"\ndiagram = "c1-context"', top=SECTION_TOP),
    DESIGN_DECISIONS: adr_page("ADR-0002", elements='["cmp.run.pipeline"]'),
    f"{CLI_WORKFLOWS}/running-a-project.md": record(
        "view",
        'view = "c3"\ndiagram = "c1-context"\n[[extra.elements]]\nid = "cmp.run.pipeline"\nname = "Pipeline"\n'
        'type = "Component"\nrole = "Runs"\n',
    ),
    f"{SECURITY}/_index.md": card("Security", root=False),
    KNOWN_GAPS: page_of(body=PROSE + "Known: THR-002 is not mitigated.\n"),
    REPORTING: page_of(body=PROSE + f"[The form]({ADVISORY}) takes a report.\n"),
    THREATS: threat_page(),
    CONTROLS: record("control", CONTROL, body=PROSE + record_section("CTL-001")),
    VIEW: record(
        "view",
        'view = "c1"\ndiagram = "c1-context"\n' + ELEMENTS,
        body=PROSE + '{{ <diagram src="c1-context" alt="Context" /> }}\n'
        + "See [the commands](@/reference/commands.md).\n",
    ),
    "diagrams/model.puml": (
        "!procedure $ctx_operator()\nPerson(ctx_operator, \"Operator\", \"runs\")\n!endprocedure\n"
        "!procedure $ctx_sauron()\nSystem(ctx_sauron, \"Sauron\", \"tests\")\n!endprocedure\n"
        "!procedure $cmp_run_pipeline()\nComponent(cmp_run_pipeline, \"Pipeline\", \"Go\", \"runs\")\n!endprocedure\n"
    ),
    "diagrams/style.puml": "skinparam shadowing false\n",
    "diagrams/c1-context.puml": "@startuml\n!include model.puml\n$ctx_operator()\n$ctx_sauron()\n$cmp_run_pipeline()\n"
    "Rel(ctx_operator, ctx_sauron, \"uses\")\n@enduml\n",
}


class Tree:
    def __init__(self, root: Path):
        self.root = root
        for rel, content in VALID.items():
            self.write(rel, content)

    def write(self, rel: str, content: str) -> None:
        path = self.root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")

    def read(self, rel: str) -> str:
        return (self.root / rel).read_text(encoding="utf-8")

    def replace(self, rel: str, old: str, new: str) -> None:
        content = self.read(rel)
        assert old in content, f"{old!r} not in {rel}"
        (self.root / rel).write_text(content.replace(old, new), encoding="utf-8")

    def remove(self, rel: str) -> None:
        (self.root / rel).unlink()

    def move(self, rel: str, to: str) -> None:
        self.write(to, self.read(rel))
        self.remove(rel)


class TestRules(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.repo = Path(self._tmp.name)
        self.docs = self.repo / "docs"
        self.tree = Tree(self.docs)

    def run_rules(self, only=None, complete=True):
        return check.run(self.docs, only, complete)

    def assertFires(self, rule, file, fragment, complete=True):
        lines = self.run_rules([rule], complete)
        self.assertTrue(
            any(line.startswith(f"{rule} {file}:") and fragment in line for line in lines),
            f"expected {rule} {file}: ...{fragment}... in {lines}",
        )

    def assertCases(self, rule, cases):
        """Each case is (name, file, old, fragment, new): the file with old replaced by new fires the rule; a new that
        is None is a file without front matter."""
        for name, file, old, fragment, new in cases:
            with self.subTest(name):
                self.setUp()
                if new is None:
                    self.tree.write(file, "# no front matter\n")
                else:
                    self.tree.replace(file, old, new)
                self.assertFires(rule, file, fragment)

    def assertPasses(self, rule, name, file, old, new):
        with self.subTest(name):
            self.setUp()
            self.tree.replace(file, old, new)
            self.assertEqual(self.run_rules([rule]), [])

    def test_valid_tree_passes_every_rule(self):
        self.assertEqual(self.run_rules(), [])

    def test_an_empty_site_passes(self):
        for rel in list(VALID):
            if rel != "config.toml":
                self.tree.remove(rel)
        self.tree.write("config.toml", CONFIG[: CONFIG.index("[extra.devlab.navigation]")] + EMPTY_NAVIGATION)
        self.assertEqual(self.run_rules(), [])

    def test_r1(self):
        catalogue = f"{REQUIREMENTS}/_index.md"
        control_record = 'id = "CTL-001"\nstatus = "implemented"'
        self.assertCases("R1", [
            ("no front matter", FEATURE, None, "no front matter", None),
            ("unknown top-level key", FEATURE, "weight = 1", "unknown front matter key 'colour'", 'colour = "red"\nweight = 1'),
            ("unknown extra key", FEATURE, 'audience = ["developer"]', "unknown extra key 'colour'", 'audience = ["developer"]\ncolour = "red"'),
            ("unknown key of a feature record", FEATURE, 'id = "FEAT-01"', "record FEAT-01: unknown key 'colour' for kind feature", 'id = "FEAT-01"\ncolour = "red"'),
            ("a feature record without an id", FEATURE, 'id = "FEAT-01"\n', "record #1: 'id' is required for kind feature", ""),
            ("bad audience", FEATURE, '["developer"]', "audience must be a list of", '["developer", "boss"]'),
            ("an audience Sauron does not have", FEATURE, '["developer"]', "audience must be a list of", '["scenario-author"]'),
            ("level is gone", FEATURE, 'audience = ["developer"]', "unknown extra key 'level' for kind feature", 'audience = ["developer"]\nlevel = "detail"'),
            ("bad kind", FEATURE, 'kind = "feature"', "kind must be one of", 'kind = "page"'),
            ("the decision kind is gone", FEATURE, 'kind = "feature"', "kind must be one of", 'kind = "decision"'),
            ("short lead", FEATURE, LEAD, "description (the lead) must be 20 to 240", 'description = "Too short"'),
            ("a page with an empty title", FEATURE, 'title = "A title"', "title must be a non-empty string", 'title = ""'),
            ("a page weight that is not an integer", FEATURE, "weight = 1", "weight must be an integer", 'weight = "1"'),
            ("a page without [extra]", "content/reference/commands.md", '[extra]\nkind = "concept"\naudience = ["developer"]\n', "[extra] table is required", ""),
            ("a section template that is empty", SYSTEM_DECISIONS, 'template = "docs.html"', "template must be a non-empty string", 'template = ""'),
            ("a section page_template that is no string", SYSTEM_DECISIONS, 'template = "docs.html"', "page_template must be a non-empty string", 'template = "docs.html"\npage_template = 3'),
            ("a slug is gone", FEATURE, "weight = 1", "unknown front matter key 'slug'", 'weight = 1\nslug = "x"'),
            ("page without weight", FEATURE, "weight = 1", "weight is required", ""),
            ("sort_by on a page", FEATURE, "weight = 1", "only allowed in a section _index.md", 'weight = 1\nsort_by = "weight"'),
            ("draft that is not a flag", FEATURE, "weight = 1", "draft must be true or false", 'weight = 1\ndraft = "yes"'),
            ("page_template on a page", FEATURE, "weight = 1", "page_template is only allowed in a section _index.md", 'weight = 1\npage_template = "doc-page.html"'),
            ("render is gone", FEATURE, "weight = 1", "unknown front matter key 'render'", "weight = 1\nrender = false"),
            ("redirect_to is gone", FEATURE, "weight = 1", "unknown front matter key 'redirect_to'", 'weight = 1\nredirect_to = "x/"'),
            ("an unlisted listing", catalogue, 'listing = "requirements"', "listing must be one of", 'listing = "tests"'),
            ("listing on a feature", FEATURE, 'audience = ["developer"]', "unknown extra key 'listing'", 'audience = ["developer"]\nlisting = "requirements"'),
            # links are keys of a record, never taxonomies
            ("taxonomies on a feature", FEATURE, "[extra]", "[taxonomies] is refused", '[taxonomies]\nelements = ["ctx.sauron"]\n[extra]'),
            ("taxonomies on a record page", FUNCTIONAL, "[extra]", "[taxonomies] is refused", '[taxonomies]\nelements = ["ctx.sauron"]\n[extra]'),
            ("taxonomies on a reference page", catalogue, "[extra]", "[taxonomies] is refused", "[taxonomies]\n[extra]"),
            ("feature without requirements", FEATURE, f"requirements = {ALL_REQUIREMENTS}\n", "record FEAT-01: 'requirements' is required for kind feature", ""),
            ("feature with an empty requirements list", FEATURE, f"requirements = {ALL_REQUIREMENTS}", "record FEAT-01: 'requirements' needs 1+ IDs", "requirements = []"),
            ("feature whose requirements are not a list", FEATURE, f"requirements = {ALL_REQUIREMENTS}", "record FEAT-01: 'requirements' must be a list of IDs", 'requirements = "REQ-F-001"'),
            ("feature without elements", FEATURE, 'elements = ["ctx.operator"]\n', "record FEAT-01: 'elements' is required for kind feature", ""),
            ("feature with an empty elements list", FEATURE, 'elements = ["ctx.operator"]', "record FEAT-01: 'elements' needs 1+ IDs", "elements = []"),
            ("a feature accepts a list", FEATURE, 'acceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]', "record FEAT-01: 'acceptance' must be a list of criterion IDs", 'acceptance = "REQ-F-001.1"'),
            ("a feature accepts strings", FEATURE, 'acceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]', "record FEAT-01: 'acceptance' must be a list of criterion IDs", "acceptance = [1]"),
            ("a feature record with a key it has not", FEATURE, 'elements = ["ctx.operator"]', "record FEAT-01: unknown key 'threats' for kind feature", 'elements = ["ctx.operator"]\nthreats = ["THR-001"]'),
            ("a feature page without records", FEATURE, feature_record(), "extra.records needs 1+ [[extra.records]] tables for kind feature", ""),
            ("a feature page with an id of its own", FEATURE, 'kind = "feature"', "unknown extra key 'id' for kind feature", 'kind = "feature"\nid = "FEAT-09"'),
            # a record page holds [[extra.records]]
            ("a record page without records", FUNCTIONAL, requirement_record("REQ-F-001", "report", 1, 2, priority="must"), "extra.records needs 1+ [[extra.records]] tables for kind requirement", ""),
            ("a record page with an id of its own", FUNCTIONAL, 'kind = "requirement"', "unknown extra key 'id' for kind requirement", 'kind = "requirement"\nid = "REQ-F-009"'),
            ("a requirement record with a key it has not", FUNCTIONAL, 'area = "report"', "record REQ-F-001: unknown key 'origin' for kind requirement", 'area = "report"\norigin = "spec"'),
            ("a requirement record with a status", FUNCTIONAL, 'area = "report"', "record REQ-F-001: unknown key 'status'", 'area = "report"\nstatus = "implemented"'),
            ("a requirement record with a link", FUNCTIONAL, 'area = "report"', "record REQ-F-001: unknown key 'elements'", 'area = "report"\nelements = ["ctx.sauron"]'),
            ("a requirement record without an area", FUNCTIONAL, 'area = "report"\n', "record REQ-F-001: 'area' is required", ""),
            ("a requirement record with a bad priority", FUNCTIONAL, 'priority = "must"', "record REQ-F-001: 'priority' must be one of", 'priority = "urgent"'),
            ("a requirement record without an id", FUNCTIONAL, 'id = "REQ-F-001"\n', "record #1: 'id' is required", ""),
            ("an adr record without elements", SYSTEM_DECISIONS, 'elements = ["ctx.sauron"]\n', "record ADR-0001: 'elements' is required for kind adr", ""),
            ("an adr record with empty elements", SYSTEM_DECISIONS, 'elements = ["ctx.sauron"]', "record ADR-0001: 'elements' needs 1+ IDs", "elements = []"),
            ("an adr record whose requirements are not a list", SYSTEM_DECISIONS, 'requirements = ["REQ-F-001"]', "record ADR-0001: 'requirements' must be a list of IDs", 'requirements = "REQ-F-001"'),
            ("an adr record keeps reviewed", SYSTEM_DECISIONS, "date = 2026-01-11", "record ADR-0001: unknown key 'reviewed'", "date = 2026-01-11\nreviewed = false"),
            ("an adr record keeps supersedes", SYSTEM_DECISIONS, "date = 2026-01-11", "record ADR-0001: unknown key 'supersedes'", 'date = 2026-01-11\nsupersedes = []'),
            ("an adr record keeps dated_by", SYSTEM_DECISIONS, "date = 2026-01-11", "record ADR-0001: unknown key 'dated_by'", 'date = 2026-01-11\ndated_by = "commit"'),
            ("an adr record keeps rules", SYSTEM_DECISIONS, "date = 2026-01-11", "record ADR-0001: 'rules' is refused: the record states the rule it sets in its own text", 'date = 2026-01-11\nrules = ["README.md"]'),
            ("an adr record keeps empty rules", DESIGN_DECISIONS, "date = 2026-01-11", "record ADR-0002: 'rules' is refused", "date = 2026-01-11\nrules = []"),
            ("records on a reference page", catalogue, 'listing = "requirements"', "unknown extra key 'records' for kind reference", 'listing = "requirements"\n[[extra.records]]\nid = "X"'),
            ("a threat without stride", THREATS, 'stride = ["T", "I"]\n', "record THR-001: 'stride' is required", ""),
            ("a bad stride letter", THREATS, '["T", "I"]', "record THR-001: 'stride' must be S, T, R, I, D or E", '["T", "X"]'),
            ("a bad likelihood", THREATS, 'likelihood = "low"', "record THR-001: 'likelihood' must be one of", 'likelihood = "rare"'),
            ("a threat without elements", THREATS, 'elements = ["ctx.sauron"]\n', "record THR-001: 'elements' is required", ""),
            ("a bad boundary", THREATS, 'boundary = "TB-1"', "record THR-001: 'boundary' must be one of", 'boundary = "TB-9"'),
            ("a control without threats", CONTROLS, 'threats = ["THR-001"]\n', "record CTL-001: 'threats' is required for kind control", ""),
            ("a control with empty threats", CONTROLS, 'threats = ["THR-001"]', "record CTL-001: 'threats' needs 1+ IDs", "threats = []"),
            ("a control without elements", CONTROLS, 'elements = ["ctx.sauron"]', "record CTL-001: 'elements' needs 1+ IDs", "elements = []"),
            ("a planned control is gone", CONTROLS, control_record, "record CTL-001: 'status' must be one of implemented, partial", 'id = "CTL-001"\nstatus = "planned"'),
            ("implemented_in is gone from a control", CONTROLS, control_record, "record CTL-001: unknown key 'implemented_in'", control_record + '\nimplemented_in = ["cli/README.md"]'),
            ("aliases on a page", FUNCTIONAL, "weight = 1", "unknown front matter key 'aliases'", 'weight = 1\naliases = ["x/"]'),
            ("aliases are not an extra key", FEATURE, 'audience = ["developer"]', "unknown extra key 'aliases' for kind feature", 'audience = ["developer"]\naliases = ["x/"]'),
            # views and their elements
            ("view without its view", VIEW, 'view = "c1"\n', "extra.view is required for kind view", ""),
            ("view with a view it has not", VIEW, 'view = "c1"', "extra.view must be one of", 'view = "c9"'),
            ("view without its diagram", VIEW, 'diagram = "c1-context"\n', "extra.diagram is required for kind view", ""),
            ("view whose diagram is empty", VIEW, 'diagram = "c1-context"', "extra.diagram must be a non-empty string", 'diagram = ""'),
            ("view without elements", VIEW, ELEMENTS, "defines its elements", ""),
            ("element missing a key", VIEW, 'name = "Operator"\n', "element ctx.operator: 'name' must be a non-empty string", ""),
            ("element unknown key", VIEW, 'type = "Person"', "element ctx.operator: unknown key 'colour'", 'type = "Person"\ncolour = "red"'),
            ("element without a role", VIEW, 'role = "Runs scenarios"\n', "element ctx.operator: 'role' must be a non-empty string", ""),
            ("element keeps does", VIEW, 'role = "Runs scenarios"', "element ctx.operator: 'does' is refused", 'role = "Runs scenarios"\ndoes = "Runs"'),
            ("element keeps technology", VIEW, 'type = "Person"', "element ctx.operator: 'technology' is refused", 'type = "Person"\ntechnology = "Go"'),
            ("element keeps source", VIEW, 'details = "Go, one binary."', "element ctx.sauron: 'source' is refused: state it on the page; an element links only its 'page'", 'details = "Go, one binary."\nsource = "README.md#some-heading"'),
            ("element details that is not a string", VIEW, 'details = "Go, one binary."', "element ctx.sauron: 'details' must be a string", "details = 3"),
            ("element page that does not exist", VIEW, 'details = "Go, one binary."', "element ctx.sauron: page architecture/nowhere.md is not a page under content/", 'details = "Go, one binary."\npage = "architecture/nowhere.md"'),
            ("element page with an anchor that does not exist", VIEW, 'details = "Go, one binary."', "element ctx.sauron: page concepts/overview.md has no heading id, record, criterion or element ID nowhere", 'details = "Go, one binary."\npage = "concepts/overview.md#nowhere"'),
            ("element page that is a card section", VIEW, 'details = "Go, one binary."', "element ctx.sauron: page reference/_index.md is not a page under content/", 'details = "Go, one binary."\npage = "reference/_index.md"'),
        ])
        self.assertPasses("R1", "draft = false is a flag", FEATURE, "weight = 1", "weight = 1\ndraft = false")
        self.assertPasses("R1", "the threats listing is known", catalogue, 'listing = "requirements"', 'listing = "threats"')
        self.assertPasses("R1", "optional ratings are known", THREATS, 'status = "accepted-gap"', 'status = "accepted-gap"\nlikelihood = "high"\nimpact = "low"')
        with self.subTest("a view that is no element page may define none"):
            self.setUp()
            self.assertEqual(self.run_rules(["R1"]), [])
        with self.subTest("an element names a page of the site, a section with a body included, with or without an anchor"):
            self.setUp()
            self.tree.write("content/reference/guide.md", page_of(body=PROSE + "## The guide {#the-guide}\n\nText.\n"))
            for page_ref in (
                "concepts/architecture/sauron-cli/_index.md",
                "specification/decisions/_index.md#adr-0001",
                "reference/guide.md#the-guide",
                "specification/requirements/functional.md#req-f-001",
                "specification/requirements/functional.md#REQ-F-001.2",
                "specification/features.md#feat-01",
            ):
                self.tree.replace(VIEW, 'details = "Go, one binary."', f'details = "Go, one binary."\npage = "{page_ref}"')
                self.assertEqual(self.run_rules(["R1"]), [], page_ref)
                self.tree.replace(VIEW, f'\npage = "{page_ref}"', "")
        with self.subTest("a page that defines elements needs them"):
            self.setUp()
            self.tree.write(f"{CLI_WORKFLOWS}/running-a-project.md", record("view", 'view = "c3"\ndiagram = "c1-context"'))
            self.assertFires("R1", f"{CLI_WORKFLOWS}/running-a-project.md", "defines its elements")
        with self.subTest("a card section _index.md needs no [extra]"):
            self.setUp()
            self.assertEqual(self.run_rules(["R1"]), [])
        with self.subTest("a section with a body is checked as a page of its kind"):
            self.setUp()
            self.tree.replace(f"{REQUIREMENTS}/_index.md", 'kind = "reference"', 'kind = "page"')
            self.assertFires("R1", f"{REQUIREMENTS}/_index.md", "kind must be one of")
            self.setUp()
            self.tree.replace(SYSTEM_DECISIONS, 'status = "accepted"', 'status = "accepted"\ncolour = "red"')
            self.assertFires("R1", SYSTEM_DECISIONS, "record ADR-0001: unknown key 'colour' for kind adr")
        with self.subTest("a section with a body keeps its section keys"):
            self.setUp()
            self.assertEqual(self.run_rules(["R1"]), [])
            self.tree.replace(SYSTEM_DECISIONS, 'sort_by = "weight"', 'sort_by = "title"')
            self.assertFires("R1", SYSTEM_DECISIONS, 'sort_by must be "weight"')
        with self.subTest("a card section has a title and an integer weight"):
            self.setUp()
            self.tree.replace("content/reference/_index.md", 'title = "Reference"', 'title = ""')
            self.assertFires("R1", "content/reference/_index.md", "title must be a non-empty string")
            self.setUp()
            self.tree.replace("content/reference/_index.md", "weight = 1", 'weight = "1"')
            self.assertFires("R1", "content/reference/_index.md", "weight must be an integer")
        for name, old, new, fragment in (
            ("a short description", LEAD, 'description = "Too short"', "description (the lead) must be 20 to 240"),
            ("no title", 'title = "Sauron"', 'title = ""', "title must be a non-empty string"),
            ("a sort_by other than weight", 'sort_by = "weight"', 'sort_by = "title"', 'sort_by must be "weight"'),
        ):
            with self.subTest(f"the root: {name}"):
                self.setUp()
                self.tree.replace("content/_index.md", old, new)
                self.assertFires("R1", "content/_index.md", fragment)
        with self.subTest("the root needs no kind or audience"):
            self.setUp()
            self.assertEqual(self.run_rules(["R1"]), [])

    def test_glossary_terms(self):
        step = '[[terms]]\nid = "step"\nterm = "Step"\nshort = "One sentence of a scenario."\n'
        self.assertCases("R1", [
            ("not TOML", GLOSSARY, "[[terms]]", "not valid TOML", "[[terms"),
            ("no list of terms", GLOSSARY, GLOSSARY_TERMS, "terms must be a list of [[terms]] tables", 'terms = "x"\n'),
            ("a duplicate id", GLOSSARY, 'id = "step"', "term id 'collection' is defined twice", 'id = "collection"'),
            ("an id that is no slug", GLOSSARY, 'id = "step"', "id must match [a-z0-9-]+", 'id = "Step"'),
            ("a missing id", GLOSSARY, 'id = "step"\n', "id must match [a-z0-9-]+", ""),
            ("a missing term", GLOSSARY, 'term = "Step"\n', "term 'step': term must be a non-empty string", ""),
            ("a missing short", GLOSSARY, 'short = "One sentence of a scenario."\n', "term 'step': short must be a non-empty string", ""),
            ("an empty short", GLOSSARY, 'short = "One sentence of a scenario."', "term 'step': short must be a non-empty string", 'short = " "'),
            ("an unknown key", GLOSSARY, step, "term 'step': unknown key 'aliases'", step + 'aliases = ["stage"]\n'),
            ("a page that is no @/ path", GLOSSARY, "@/specification/requirements/functional.md#req-f-001", "must be an @/ path", "https://example.com/x"),
            ("a page that names no page", GLOSSARY, "@/specification/requirements/functional.md", "names no page", "@/specification/requirements/gone.md"),
            ("a page whose anchor it lacks", GLOSSARY, "#req-f-001", "has no anchor #req-f-009", "#req-f-009"),
        ])
        with self.subTest("a term with no page, and a page with no anchor, pass"):
            self.setUp()
            self.tree.replace(GLOSSARY, "#req-f-001", "")
            self.assertEqual(self.run_rules(["R1", "R11", "R15"]), [])
        with self.subTest("no glossary file passes"):
            self.setUp()
            self.tree.remove(GLOSSARY)
            self.assertEqual(self.run_rules(), [])
        with self.subTest("a placeholder in a short"):
            self.setUp()
            self.tree.replace(GLOSSARY, "One sentence", "TODO one sentence")
            self.assertFires("R11", GLOSSARY, "placeholder")
        with self.subTest("a README word in a short"):
            self.setUp()
            self.tree.replace(GLOSSARY, "One sentence of a scenario.", "One sentence, as the README says.")
            self.assertFires("R15", GLOSSARY, "names a file of the repository")
        with self.subTest("a README word in a term"):
            self.setUp()
            self.tree.replace(GLOSSARY, 'term = "Step"', 'term = "The README step"')
            self.assertFires("R15", GLOSSARY, "names a file of the repository")
        with self.subTest("a Go file in a short"):
            self.setUp()
            self.tree.replace(GLOSSARY, "One sentence of a scenario.", "One sentence, matched in binder.go.")
            self.assertFires("R15", GLOSSARY, "'binder.go' names code")

    def test_r2(self):
        def swap(file, old, new):
            return lambda t: t.replace(file, old, new)

        cases = [
            ("duplicate", swap(THREATS, 'id = "THR-002"', 'id = "THR-001"'), THREATS, "THR-001 is already defined"),
            ("no scheme", swap(FUNCTIONAL, 'id = "REQ-F-001"', 'id = "REQ-001"'), FUNCTIONAL, "REQ-001 matches no ID scheme"),
            ("the DEC scheme is gone", swap(SYSTEM_DECISIONS, 'id = "ADR-0001"', 'id = "DEC-001"'), SYSTEM_DECISIONS, "DEC-001 matches no ID scheme"),
            ("wrong digits", swap(FEATURE, 'id = "FEAT-01"', 'id = "FEAT-001"'), FEATURE, "needs a 2-digit number"),
            ("a feature outside Features", lambda t: t.move(FEATURE, "content/concepts/other.md"), "content/concepts/other.md", "FEAT-01 must be defined in content/specification/features.md"),
            ("wrong kind", swap(FEATURE, 'id = "FEAT-01"', 'id = "ADR-0003"'), FEATURE, "belongs to a adr page"),
            ("a requirement on the threats page", swap(THREATS, 'id = "THR-002"', 'id = "REQ-F-002"'), THREATS, "REQ-F-002 must be defined in content/specification/requirements/functional.md"),
            ("a threat on the controls page", swap(CONTROLS, 'id = "CTL-001"', 'id = "THR-003"'), CONTROLS, "THR-003 must be defined in content/specification/security/threats.md"),
            ("a control on the threats page", swap(THREATS, 'id = "THR-002"', 'id = "CTL-002"'), THREATS, "CTL-002 must be defined in content/specification/security/controls.md"),
            ("bad non-functional scheme", swap(QUALITY_ATTRIBUTES, 'id = "NFR-SEC-001"', 'id = "NFR-XXX-001"'), QUALITY_ATTRIBUTES, "NFR-XXX-001 matches no ID scheme"),
            ("the usability scheme is gone", swap(QUALITY_ATTRIBUTES, 'id = "NFR-SEC-001"', 'id = "NFR-USE-001"'), QUALITY_ATTRIBUTES, "NFR-USE-001 matches no ID scheme"),
            ("a constraint among the quality attributes", swap(QUALITY_ATTRIBUTES, 'id = "NFR-SEC-001"', 'id = "NFR-SUP-001"'), QUALITY_ATTRIBUTES, "NFR-SUP-001 must be defined in content/specification/requirements/constraints.md"),
            ("a quality attribute among the constraints", swap(CONSTRAINTS, 'id = "NFR-PRT-001"', 'id = "NFR-OBS-001"'), CONSTRAINTS, "NFR-OBS-001 must be defined in content/specification/requirements/quality-attributes.md"),
            ("an adr outside Decisions and the containers", lambda t: t.move(SYSTEM_DECISIONS, "content/other/system.md"), "content/other/system.md", "ADR-0001 must be defined in content/specification/decisions/_index.md"),
            ("an adr on a nested page of Decisions", lambda t: t.move(SYSTEM_DECISIONS, "content/specification/decisions/nested/other.md"), "content/specification/decisions/nested/other.md", "ADR-0001 must be defined in content/specification/decisions/_index.md"),
            ("an adr on a container page outside Decisions", lambda t: t.move(DESIGN_DECISIONS, f"{CLI_WORKFLOWS}/notes.md"), f"{CLI_WORKFLOWS}/notes.md", "ADR-0002 must be defined in content/specification/decisions/_index.md or"),
            ("an adr of a container that names none of its components", swap(DESIGN_DECISIONS, 'elements = ["cmp.run.pipeline"]', 'elements = ["ctx.sauron"]'), DESIGN_DECISIONS, "record ADR-0002: elements name no component of the container sauron-cli"),
            ("an adr of a container that names another container's component", swap(DESIGN_DECISIONS, 'elements = ["cmp.run.pipeline"]', 'elements = ["ctx.sauron", "cmp.sdk.x"]'), DESIGN_DECISIONS, "elements name no component of the container sauron-cli"),
            ("an adr defined on both pages", lambda t: t.write(SYSTEM_DECISIONS, adr_page("ADR-0001", "ADR-0002")), DESIGN_DECISIONS, "ADR-0002 is already defined"),
            ("element with a hyphen", swap(VIEW, "ctx.operator", "ctx.my-operator"), VIEW, "matches no ID scheme"),
            ("element on the wrong page", swap(VIEW, 'id = "ctx.operator"', 'id = "ctr.operator"'), VIEW, "ctr.operator must be defined in content/concepts/architecture/containers.md"),
            ("a run component on its workflow page", swap(VIEW, 'id = "ctx.operator"', 'id = "cmp.run.other"'), VIEW, f"cmp.run.other must be defined in content/{CLI_WORKFLOWS.removeprefix('content/')}/running-a-project.md"),
            ("a step component on its workflow page", swap(VIEW, 'id = "ctx.operator"', 'id = "cmp.int.executor"'), VIEW, "cmp.int.executor must be defined in content/concepts/architecture/sauron-cli/executing-a-step.md"),
            ("a host component on its workflow page", swap(VIEW, 'id = "ctx.operator"', 'id = "cmp.host.registry"'), VIEW, "cmp.host.registry must be defined in content/concepts/architecture/sauron-cli/hosting-plugins.md"),
            ("an SDK component on its workflow page", swap(VIEW, 'id = "ctx.operator"', 'id = "cmp.sdk.extension"'), VIEW, "cmp.sdk.extension must be defined in content/concepts/architecture/sauron-plugin/serving-a-plugin-call.md"),
            ("a criterion defined twice", swap(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "REQ-F-001.1"'), FUNCTIONAL, "REQ-F-001.1 is already defined"),
            ("a criterion of a requirement on another page", swap(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "NFR-SEC-001.2"'), FUNCTIONAL, "NFR-SEC-001.2 must be defined in content/specification/requirements/quality-attributes.md"),
            ("a criterion with a one-digit requirement number", swap(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "REQ-F-1.2"'), FUNCTIONAL, "REQ-F-1.2 needs a 3-digit number"),
            ("a criterion in no scheme", swap(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "AC-001.2"'), FUNCTIONAL, "AC-001.2 matches no ID scheme"),
            ("a criterion without a number", swap(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "REQ-F-001."'), FUNCTIONAL, "REQ-F-001. matches no ID scheme"),
            ("a test case ID", swap(FUNCTIONAL, 'id = "REQ-F-001"', 'id = "ITC-001"'), FUNCTIONAL, "ITC-001 matches no ID scheme"),
            # a record page's sections are its records
            ("a record without a heading id", swap(FUNCTIONAL, "## A record {#req-f-001}", "## A record"), FUNCTIONAL, "the heading '## A record' has no {#id}"),
            ("a heading with another record's id", swap(FUNCTIONAL, "{#req-f-001}", "{#req-f-002}"), FUNCTIONAL, "the heading '## A record' is {#req-f-002} where record REQ-F-001 is due ({#req-f-001})"),
            ("a heading with the id in upper case", swap(FUNCTIONAL, "{#req-f-001}", "{#REQ-F-001}"), FUNCTIONAL, "is {#REQ-F-001} where record REQ-F-001 is due"),
            ("a heading after the last record", lambda t: t.replace(FUNCTIONAL, "Why it is a requirement", "Why it is a requirement.\n\n## More {#more}\n\nWords.\n\nWhy it is a requirement"), FUNCTIONAL, "the heading '## More' is no record: nothing follows the last record"),
            ("a record without a section", lambda t: t.replace(THREATS, record_section("THR-002"), ""), THREATS, "record THR-002 has no '## <title> {#thr-002}' section"),
            ("records out of ID order", lambda t: t.write(THREATS, threat_page("THR-002", "THR-001")), THREATS, "records are in ID order: THR-001 comes after THR-002"),
            ("quality attributes out of order", lambda t: t.write(QUALITY_ATTRIBUTES, record("requirement", requirement_record("NFR-SEC-001", "a", 1) + requirement_record("NFR-OBS-001", "b", 1), body=PROSE + record_section("NFR-SEC-001") + record_section("NFR-OBS-001"))), QUALITY_ATTRIBUTES, "records are in ID order: NFR-OBS-001 comes after NFR-SEC-001"),
            ("a lead that is a list", swap(FUNCTIONAL, RECORD_LEAD, "- one item, then another, then a third"), FUNCTIONAL, "the first block under '## A record' must be a paragraph of 20 to 240 characters"),
            ("a lead that is a block component", swap(FUNCTIONAL, RECORD_LEAD, '{% <devlab.callout type="info" title="Note"> %}\nA note long enough to be a lead.\n{% </devlab.callout> %}'), FUNCTIONAL, "must be a paragraph of 20 to 240 characters"),
            ("a lead that is too short", swap(FUNCTIONAL, RECORD_LEAD, "Too short."), FUNCTIONAL, "must be a paragraph of 20 to 240 characters"),
            ("a lead that is too long", swap(FUNCTIONAL, RECORD_LEAD, "word " * 60), FUNCTIONAL, "must be a paragraph of 20 to 240 characters"),
            ("a section that starts with a subheading", swap(SYSTEM_DECISIONS, f"{RECORD_LEAD}\n\n### Context", "### Context"), SYSTEM_DECISIONS, "must be a paragraph of 20 to 240 characters"),
            ("a feature heading with another feature's id", swap(FEATURE, "{#feat-01}", "{#feat-02}"), FEATURE, "the heading '## A record' is {#feat-02} where record FEAT-01 is due ({#feat-01})"),
            ("a feature without a section", lambda t: t.replace(FEATURE, record_section("FEAT-01", text=FEATURE_TEXT), ""), FEATURE, "record FEAT-01 has no '## <title> {#feat-01}' section"),
            ("a feature whose lead is too short", swap(FEATURE, RECORD_LEAD, "Too short."), FEATURE, "must be a paragraph of 20 to 240 characters"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R2", file, fragment)
        with self.subTest("a section with a body is a record page"):
            self.setUp()
            self.tree.replace(SYSTEM_DECISIONS, "{#adr-0001}", "{#adr-0002}")
            self.assertFires("R2", SYSTEM_DECISIONS, "is {#adr-0002} where record ADR-0001 is due")
        with self.subTest("a lead of exactly 20 and of 240 characters"):
            self.setUp()
            for lead in ("x" * 20, "x" * 240):
                self.tree.replace(FUNCTIONAL, RECORD_LEAD, lead)
                self.assertEqual(self.run_rules(["R2"]), [])
                self.tree.replace(FUNCTIONAL, lead, RECORD_LEAD)
        with self.subTest("a lead that runs over several lines"):
            self.setUp()
            self.tree.replace(FUNCTIONAL, RECORD_LEAD, "The first line of the lead\nand the second line of the lead.")
            self.assertEqual(self.run_rules(["R2"]), [])

    def test_r2_allows_a_gap_in_the_numbers(self):
        self.tree.write(THREATS, threat_page("THR-001", "THR-004"))
        self.assertEqual(self.run_rules(["R2"]), [])

    def test_r2_allows_a_gap_in_the_criteria(self):
        self.tree.replace(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "REQ-F-001.7"')
        self.assertEqual(self.run_rules(["R2"]), [])

    def test_r2_puts_each_scheme_on_its_page(self):
        for rid, page_path in (
            ("REQ-F-001", "specification/requirements/functional.md"),
            *((f"NFR-{q}-001", "specification/requirements/quality-attributes.md") for q in ("SEC", "OBS", "REL", "PRF", "MNT")),
            *((f"NFR-{q}-001", "specification/requirements/constraints.md") for q in ("PRT", "SUP")),
            ("THR-001", "specification/security/threats.md"),
            ("CTL-001", "specification/security/controls.md"),
            ("FEAT-03", "specification/features.md"),
        ):
            with self.subTest(rid):
                home = check.home(rid)
                self.assertEqual(home.where.pattern, check.re.escape(page_path))
                if rid.startswith(("REQ", "NFR")):
                    self.assertEqual(check.home(f"{rid}.4"), home)
        for rid in ("ADR-0001", "ADR-0026"):
            with self.subTest(rid):
                home = check.home(rid)
                self.assertEqual(home.kind, "adr")
                for path in ("specification/decisions/_index.md", "specification/decisions/sauron-cli.md", "specification/decisions/sauron-plugin.md"):
                    self.assertTrue(home.where.fullmatch(path), path)
                for path in ("decisions/system.md", "specification/decisions/nested/system.md", "concepts/architecture/sauron-cli/_index.md", "security/threats.md", "specification/security/threats.md"):
                    self.assertFalse(home.where.fullmatch(path), path)
        for rid in ("ITC-001", "NFR-USE-001", "NFR-USE-001.1"):
            with self.subTest(rid):
                self.assertIsNone(check.home(rid))
        self.assertEqual(check.container_components("sauron-cli"), ("cmp.run.", "cmp.int.", "cmp.host."))
        self.assertEqual(check.container_components("sauron-plugin"), ("cmp.sdk.",))
        self.assertEqual(check.container_components("sauron-other"), ())

    def test_r3(self):
        cases = [
            ("feature requirements", FEATURE, '"NFR-SEC-001", "NFR-PRT-001"]', '"NFR-SEC-001", "NFR-PRT-009"]', "FEAT-01 requirements: NFR-PRT-009 is not defined"),
            ("feature elements", FEATURE, '"ctx.operator"', '"ctx.nobody"', "FEAT-01 elements: ctx.nobody is not defined"),
            ("a requirement among a feature's elements", FEATURE, 'elements = ["ctx.operator"]', 'elements = ["REQ-F-001"]', "FEAT-01 elements: REQ-F-001 is not a elements ID"),
            ("an adr record's requirements", SYSTEM_DECISIONS, 'requirements = ["REQ-F-001"]', 'requirements = ["REQ-F-009"]', "ADR-0001 requirements: REQ-F-009 is not defined"),
            ("an adr record's elements", SYSTEM_DECISIONS, 'elements = ["ctx.sauron"]', 'elements = ["ctx.nobody"]', "ADR-0001 elements: ctx.nobody is not defined"),
            ("a control record's threats", CONTROLS, 'threats = ["THR-001"]', 'threats = ["THR-009"]', "CTL-001 threats: THR-009 is not defined"),
            ("a control record's threats that is a requirement", CONTROLS, 'threats = ["THR-001"]', 'threats = ["REQ-F-001"]', "CTL-001 threats: REQ-F-001 is not a threats ID"),
            ("a threat record's elements", THREATS, 'elements = ["ctx.sauron"]', 'elements = ["ctx.nobody"]', "THR-001 elements: ctx.nobody is not defined"),
            ("ref", FEATURE, '<ref id="ADR-0001"', '<ref id="ADR-0099"', '<ref id="ADR-0099" />'),
            ("a ref to a criterion that does not exist", FEATURE, '<ref id="ADR-0001"', '<ref id="REQ-F-001.9"', '<ref id="REQ-F-001.9" />'),
            ("a ref to a test case", FEATURE, '<ref id="ADR-0001"', '<ref id="ITC-001"', '<ref id="ITC-001" />'),
            ("a criterion in a feature's requirements", FEATURE, '"NFR-PRT-001"]', '"NFR-PRT-001", "REQ-F-001.1"]', "FEAT-01 requirements: REQ-F-001.1 is a criterion, not a requirement ID"),
            ("a criterion in the requirements of an adr", SYSTEM_DECISIONS, 'requirements = ["REQ-F-001"]', 'requirements = ["REQ-F-001.1"]', "ADR-0001 requirements: REQ-F-001.1 is a criterion, not a requirement ID"),
            ("an undefined requirement criterion", FEATURE, '"NFR-SEC-001.1"', '"NFR-SEC-001.9"', "acceptance: NFR-SEC-001.9 is not defined by any page"),
            ("an acceptance entry that is a requirement", FEATURE, '"NFR-SEC-001.1"', '"NFR-SEC-001"', "acceptance: NFR-SEC-001 is not a criterion ID"),
            ("an acceptance entry that is an element", FEATURE, '"NFR-SEC-001.1"', '"ctx.sauron"', "acceptance: ctx.sauron is not a criterion ID"),
            ("a criterion of a requirement the feature does not list", FEATURE, f"requirements = {ALL_REQUIREMENTS}", 'requirements = ["REQ-F-001", "NFR-PRT-001"]', "acceptance: NFR-SEC-001.1 is a criterion of NFR-SEC-001, which this feature does not list"),
            ("an acceptance entry of a test case", FEATURE, '"NFR-SEC-001.1"', '"ITC-001"', "acceptance: ITC-001 is not a criterion ID"),
        ]
        self.assertCases("R3", [(name, file, old, fragment, new) for name, file, old, new, fragment in cases])
        with self.subTest("a ref to a criterion resolves"):
            self.setUp()
            self.tree.replace(FEATURE, '<ref id="ADR-0001"', '<ref id="REQ-F-001.2"')
            self.assertEqual(self.run_rules(["R3"]), [])
        with self.subTest("a ref to a criterion of another page resolves"):
            self.setUp()
            self.tree.replace(FEATURE, '<ref id="ADR-0001"', '<ref id="NFR-PRT-001.1"')
            self.assertEqual(self.run_rules(["R3"]), [])
        with self.subTest("a feature may accept nothing"):
            self.setUp()
            self.tree.replace(FEATURE, 'acceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]', "acceptance = []")
            self.assertEqual(self.run_rules(["R3"]), [])
        with self.subTest("a feature that has no acceptance"):
            self.setUp()
            self.tree.replace(FEATURE, '\nacceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]', "")
            self.assertEqual(self.run_rules(["R3"]), [])

    def test_r4(self):
        both = f"requirements = {ALL_REQUIREMENTS}"
        without = lambda requirement: both.replace(f', "{requirement}"', "")  # noqa: E731
        cases = [
            ("functional not in a feature", lambda t: t.replace(FEATURE, both, 'requirements = ["NFR-SEC-001", "NFR-PRT-001"]'), FUNCTIONAL, "REQ-F-001 is not in the requirements of any feature"),
            ("functional linked only from an adr", lambda t: t.replace(FEATURE, both, 'requirements = ["NFR-SEC-001", "NFR-PRT-001"]'), FUNCTIONAL, "REQ-F-001 is not in the requirements of any feature"),
            ("functional linked only from a control", lambda t: (t.replace(FEATURE, both, 'requirements = ["NFR-SEC-001", "NFR-PRT-001"]'), t.replace(CONTROLS, 'threats = ["THR-001"]', 'threats = ["THR-001"]\nrequirements = ["REQ-F-001"]')), FUNCTIONAL, "REQ-F-001 is not in the requirements of any feature"),
            ("a quality attribute not linked", lambda t: t.replace(FEATURE, both, 'requirements = ["REQ-F-001", "NFR-PRT-001"]'), QUALITY_ATTRIBUTES, "NFR-SEC-001 is not in the requirements"),
            ("a constraint not linked", lambda t: t.replace(FEATURE, both, 'requirements = ["REQ-F-001", "NFR-SEC-001"]'), CONSTRAINTS, "NFR-PRT-001 is not in the requirements"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R4", file, fragment)
        for name, requirement in (("a quality attribute", "NFR-SEC-001"), ("a constraint", "NFR-PRT-001")):
            with self.subTest(f"{name} linked from a control"):
                self.setUp()
                self.tree.replace(FEATURE, both, without(requirement))
                self.tree.replace(CONTROLS, 'threats = ["THR-001"]', f'threats = ["THR-001"]\nrequirements = ["{requirement}"]')
                self.assertEqual(self.run_rules(["R4"]), [])
            with self.subTest(f"{name} linked from an ADR on either page"):
                for file in (SYSTEM_DECISIONS, DESIGN_DECISIONS):
                    self.setUp()
                    self.tree.replace(FEATURE, both, without(requirement))
                    self.tree.replace(file, 'requirements = ["REQ-F-001"]', f'requirements = ["REQ-F-001", "{requirement}"]')
                    self.assertEqual(self.run_rules(["R4"]), [])
        with self.subTest("runs only under complete"):
            self.setUp()
            self.tree.replace(FEATURE, both, 'requirements = ["NFR-SEC-001", "NFR-PRT-001"]')
            self.assertEqual(self.run_rules(["R4"], complete=False), [])
            self.assertNotEqual(self.run_rules(["R4"], complete=True), [])

    def test_r5(self):
        cases = [
            ("status", SYSTEM_DECISIONS, 'status = "accepted"', "ADR-0001: status must be one of", 'status = "approved"'),
            ("no date", SYSTEM_DECISIONS, "date = 2026-01-11\n", "ADR-0001: date must be a date", ""),
            ("bad date", SYSTEM_DECISIONS, "date = 2026-01-11", "ADR-0001: date must be a date", 'date = "yesterday"'),
            ("deprecated is no status", SYSTEM_DECISIONS, 'status = "accepted"', "ADR-0001: status must be one of proposed, accepted, superseded", 'status = "deprecated"'),
            ("a heading is missing", SYSTEM_DECISIONS, "### Consequences", "ADR-0001: no text under '### Consequences'", "### Outcome"),
            ("a heading is empty", SYSTEM_DECISIONS, f"### Alternatives considered\n\n{PROSE}", "ADR-0001: no text under '### Alternatives considered'", "### Alternatives considered\n"),
            ("a heading is only in a fenced block", SYSTEM_DECISIONS, "### Decision", "ADR-0001: no text under '### Decision'", "```\n### Decision\n```\n### Other"),
            ("a heading of an adr of a container", DESIGN_DECISIONS, "### Context", "ADR-0002: no text under '### Context'", "### Background"),
            ("status of an adr of a container", DESIGN_DECISIONS, 'status = "accepted"', "ADR-0002: status must be one of", 'status = "approved"'),
            ("a draft is not exempt", SYSTEM_DECISIONS, "weight = 1", "ADR-0001: no text under '### Consequences'", "weight = 1\ndraft = true"),
        ]
        for name, file, old, fragment, new in cases:
            with self.subTest(name):
                self.setUp()
                self.tree.replace(file, old, new)
                if name == "a draft is not exempt":
                    self.tree.replace(file, f"### Consequences\n\n{PROSE}", "### Consequences\n")
                self.assertFires("R5", file, fragment)
        for name, filler in (("a lone sub-heading", "#### None yet\n"), ("only an HTML comment", "<!-- the user fills this in at U2 -->\n")):
            with self.subTest(f"{name} is no text"):
                self.setUp()
                self.tree.replace(SYSTEM_DECISIONS, f"### Alternatives considered\n\n{PROSE}", f"### Alternatives considered\n\n{filler}")
                self.assertFires("R5", SYSTEM_DECISIONS, "ADR-0001: no text under '### Alternatives considered'")
        with self.subTest("the text of a sub-heading is under its heading"):
            self.setUp()
            self.tree.replace(SYSTEM_DECISIONS, f"### Decision\n\n{PROSE}", "### Decision\n\n#### Detail\n\nText.\n")
            self.assertEqual(self.run_rules(["R5"]), [])
        with self.subTest("a record is judged by its own section"):
            self.setUp()
            self.tree.write(SYSTEM_DECISIONS, adr_page("ADR-0001", "ADR-0003"))
            self.tree.replace(SYSTEM_DECISIONS, f"## A record {{#adr-0003}}\n\n{RECORD_LEAD}\n\n{ADR_TEXT}", f"## A record {{#adr-0003}}\n\n{RECORD_LEAD}\n\n")
            lines = self.run_rules(["R5"])
            self.assertEqual(len(lines), 4)
            self.assertTrue(all("ADR-0003: no text under" in line for line in lines), lines)

    @staticmethod
    def too_many_elements(tree):
        extra = range(12)
        tree.replace("diagrams/c1-context.puml", "$ctx_sauron()", "".join(f"$x{i}()\n" for i in extra) + "$ctx_sauron()")
        tree.replace("diagrams/model.puml", "!procedure $ctx_sauron()", "".join(f'System(x{i}, "X", "x")\n' for i in extra) + "!procedure $ctx_sauron()")

    def test_r6(self):
        puml = "diagrams/c1-context.puml"
        cases = [
            ("model alias without an element", lambda t: t.replace("diagrams/model.puml", "!procedure $ctx_sauron()", 'Person(ctx_ghost, "Ghost", "x")\n!procedure $ctx_sauron()'), "diagrams/model.puml", "ctx_ghost is defined in the model"),
            ("element without a model alias", lambda t: t.replace("diagrams/model.puml", 'System(ctx_sauron, "Sauron", "tests")', ""), VIEW, "element ctx.sauron has no alias ctx_sauron"),
            ("Rel endpoint undefined", lambda t: t.replace(puml, "ctx_sauron, \"uses\"", "ctx_nowhere, \"uses\""), puml, "Rel endpoint ctx_nowhere"),
            ("element never called", lambda t: t.replace(puml, "$ctx_operator()\n", ""), VIEW, "element ctx.operator is not called by any view"),
            ("more than 13 elements", self.too_many_elements, puml, "shows 15 elements, at most 13"),
            ("Rel endpoint not shown in the view", lambda t: t.replace(puml, "$ctx_operator()\n", ""), puml, "Rel endpoint ctx_operator is not shown in this view"),
            ("element macro written in a view", lambda t: t.replace(puml, "$ctx_sauron()", '$ctx_sauron()\nSystem(ctx_x, "X", "x")'), puml, "defines ctx_x itself"),
            ("element macros count toward the limit", lambda t: t.replace(puml, "$ctx_sauron()", "$ctx_sauron()\n" + "".join(f'System_Ext(x{i}, "X", "x")\n' for i in range(12))), puml, "shows 15 elements, at most 13"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R6", file, fragment)
        with self.subTest("no model.puml and no elements"):
            self.setUp()
            self.tree.remove("diagrams/model.puml")
            self.tree.remove("diagrams/c1-context.puml")
            self.tree.replace(VIEW, ELEMENTS, "")
            self.tree.remove(f"{CLI_WORKFLOWS}/running-a-project.md")
            self.assertEqual(self.run_rules(["R6"]), [])
        with self.subTest("comments are ignored"):
            self.setUp()
            self.tree.replace(puml, "$ctx_sauron()", "$ctx_sauron()\n' Rel(ctx_sauron, ctx_ghost, \"x\")\n/' Rel(ctx_a, ctx_b, \"x\") '/")
            self.assertEqual(self.run_rules(["R6"]), [])

    @staticmethod
    def uncontrolled(tree):
        tree.replace(CONTROLS, "THR-001", "THR-002")
        tree.replace(THREATS, 'status = "accepted-gap"', 'status = "mitigated"')

    def test_r7(self):
        cases = [
            ("uncontrolled and not a gap", self.uncontrolled, THREATS, "THR-001 is in the threats of no control and is not an accepted-gap"),
            ("gap not on known-gaps", lambda t: t.replace(KNOWN_GAPS, "THR-002", "nothing"), THREATS, "THR-002 is an accepted-gap that content/specification/security/known-gaps.md does not reference"),
            ("gap without known-gaps", lambda t: t.remove(KNOWN_GAPS), THREATS, "known-gaps.md does not reference"),
            ("a threat that a control no longer names", lambda t: t.replace(CONTROLS, 'threats = ["THR-001"]', 'threats = ["THR-002"]'), THREATS, "THR-001 is in the threats of no control"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R7", file, fragment)
        with self.subTest("a gap that a control mitigates needs no known-gaps entry"):
            self.setUp()
            self.tree.replace(CONTROLS, 'threats = ["THR-001"]', 'threats = ["THR-001", "THR-002"]')
            self.tree.remove(KNOWN_GAPS)
            self.assertEqual(self.run_rules(["R7"]), [])

    def test_r8(self):
        story = "content/concepts/overview.md"
        cases = [
            ("no lead", lambda t: t.replace(story, LEAD, 'description = "  "'), story, "no lead"),
            ("no audience", lambda t: t.replace(story, 'audience = ["developer"]', "audience = []"), story, "no audience"),
            ("a takeaways block on a concept page", lambda t: t.replace(story, "- one point\n", TAKEAWAYS), story, "a takeaways block is for a feature page only, not kind concept"),
            ("a takeaways block on a reference page", lambda t: t.replace(f"{REQUIREMENTS}/_index.md", PROSE, PROSE + TAKEAWAYS), f"{REQUIREMENTS}/_index.md", "a takeaways block is for a feature page only, not kind reference"),
            ("a callout of another type is no takeaways", lambda t: t.replace(FEATURE, 'type="tip"', 'type="info"'), FEATURE, "the section '## A record' has no takeaways block"),
            ("a callout of another title is no takeaways", lambda t: t.replace(FEATURE, 'title="Takeaways"', 'title="Summary"'), FEATURE, "the section '## A record' has no takeaways block"),
            ("no takeaways on a feature", lambda t: t.replace(FEATURE, TAKEAWAYS_OPEN, NOTE_OPEN), FEATURE, "the section '## A record' has no takeaways block"),
            ("a fourth bullet", lambda t: t.replace(FEATURE, "- one point", "- one\n- two\n- three\n- four"), FEATURE, "a takeaways block has 4 bullets, at most 3"),
            ("a fourth bullet, numbered", lambda t: t.replace(FEATURE, "- one point", "1. one\n2. two\n3. three\n4. four"), FEATURE, "a takeaways block has 4 bullets, at most 3"),
            ("a fourth bullet on a feature", lambda t: t.replace(FEATURE, "- one point", "* one\n* two\n* three\n* four"), FEATURE, "a takeaways block has 4 bullets, at most 3"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R8", file, fragment)
        with self.subTest("a view needs no takeaways"):
            self.setUp()
            self.assertEqual(self.run_rules(["R8"]), [])
        with self.subTest("a record page needs no takeaways"):
            self.setUp()
            self.assertEqual(self.run_rules(["R8"]), [])
        with self.subTest("a callout that is not a Takeaways callout may stand on a concept page"):
            self.setUp()
            self.tree.replace(story, "- one point\n", NOTE_OPEN + "\nA note.\n{% </devlab.callout> %}\n")
            self.assertEqual(self.run_rules(["R8"]), [])
        with self.subTest("the root and a card section have no lead, audience or takeaways"):
            self.setUp()
            self.assertEqual(self.run_rules(["R8"]), [])
        with self.subTest("three bullets pass"):
            self.setUp()
            self.tree.replace(FEATURE, "- one point", "- one\n- two\n- three")
            self.assertEqual(self.run_rules(["R8"]), [])
        with self.subTest("a section with a body is a page: it needs its lead and audience"):
            self.setUp()
            self.tree.replace(SYSTEM_DECISIONS, 'audience = ["developer"]', "audience = []")
            self.assertFires("R8", SYSTEM_DECISIONS, "no audience")
        with self.subTest("every feature has its own takeaways block"):
            self.setUp()
            self.tree.write(FEATURE, feature_page("FEAT-01", "FEAT-02"))
            self.assertEqual(self.run_rules(["R8"]), [])
            content = self.tree.read(FEATURE)
            self.tree.write(FEATURE, content.replace(TAKEAWAYS, "", 1))
            self.assertFires("R8", FEATURE, "the section '## A record' has no takeaways block")

    def test_r9(self):
        cases = [
            ("missing puml", lambda t: t.replace(VIEW, '<diagram src="c1-context"', '<diagram src="c9-missing"'), VIEW, "diagrams/c9-missing.puml does not exist"),
            ("missing extra.diagram", lambda t: t.replace(VIEW, 'diagram = "c1-context"', 'diagram = "c9-missing"'), VIEW, "extra.diagram: diagrams/c9-missing.puml does not exist"),
            ("unused view", lambda t: t.write("diagrams/c2-containers.puml", "@startuml\n@enduml\n"), "diagrams/c2-containers.puml", "no page shows this view"),
            ("orphaned svg", lambda t: t.write("static/diagrams/c9-old.svg", "<svg/>\n"), "static/diagrams/c9-old.svg", "no diagrams/c9-old.puml"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R9", file, fragment)

    def test_r10(self):
        link = REPO
        story = "content/concepts/overview.md"
        contract = f"{REPO}plugin-sdk/extension.proto"
        cases = [
            ("body link to a missing file", lambda t: t.replace(PLUGIN_CONTRACT, contract, link + "gone.proto"), PLUGIN_CONTRACT, "gone.proto does not exist"),
            ("body link to a missing directory", lambda t: t.replace(PLUGIN_CONTRACT, contract, link.replace("blob", "tree") + "plugin-sdk/nope"), PLUGIN_CONTRACT, "plugin-sdk/nope does not exist"),
            ("repository URL in another case", lambda t: t.replace(PLUGIN_CONTRACT, contract, "https://github.com/Raitonbl/sauron/blob/main/nope.proto"), PLUGIN_CONTRACT, "nope.proto does not exist"),
            ("relative link out of the site", lambda t: t.replace(story, "- one point", "- one point [x](../../cli/NOPE.md)"), story, "relative link ../../cli/NOPE.md"),
            ("relative link to a page", lambda t: t.replace(story, "- one point", "- one point [x](../next/)"), story, "relative link ../next/"),
            ("relative link to the generated vocabulary pages", lambda t: t.replace(story, "- one point", "- one point [x](../vocabulary/gitlab-ci/)"), story, "relative link ../vocabulary/gitlab-ci/"),
            ("root-relative link", lambda t: t.replace(story, "- one point", "- one point [x](/cli/README.md)"), story, "relative link /cli/README.md"),
            ("relative link in a reference definition", lambda t: t.replace(story, "- one point", "- one point [x][n]\n\n[n]: ../../cli/notes.md"), story, "relative link ../../cli/notes.md"),
            ("relative link in a reference definition in angle brackets", lambda t: t.replace(story, "- one point", "- one point [x][n]\n\n[n]: <../../AGENTS.md>"), story, "relative link ../../AGENTS.md"),
            ("relative link in an HTML anchor", lambda t: t.replace(story, "- one point", '- one point <a href="../../../cli/notes.md">x</a>'), story, "relative link ../../../cli/notes.md"),
            ("the footer note names another version", lambda t: t.replace("../cli/package.json", '"1.0.0"', '"0.1.0"'), "config.toml", "footer note 'Sauron 1.0.0' is not 'Sauron 0.1.0'"),
            ("the footer note names another product", lambda t: t.replace("config.toml", 'note = "Sauron 1.0.0"', 'note = "Other 1.0.0"'), "config.toml", "footer note 'Other 1.0.0' is not 'Sauron 1.0.0'"),
            ("the footer note has no version", lambda t: t.replace("config.toml", 'note = "Sauron 1.0.0"', 'note = "Sauron"'), "config.toml", "footer note 'Sauron' is not 'Sauron 1.0.0'"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R10", file, fragment)
        with self.subTest("a directory and a file with an anchor pass"):
            self.setUp()
            self.tree.replace(PLUGIN_CONTRACT, contract, link.replace("blob", "tree") + "plugin-sdk) and [y](" + contract + "#anchor")
            self.assertEqual(self.run_rules(["R10"]), [])
        with self.subTest("a link to a file of static/ passes"):
            self.setUp()
            self.assertEqual(self.run_rules(["R10"]), [])
        with self.subTest("a footnote and an HTML anchor with no href pass"):
            self.setUp()
            self.tree.replace(story, "- one point", '- one point[^1] <a id="mark"></a>\n\n[^1]: a note on it')
            self.assertEqual(self.run_rules(["R10"]), [])

    def test_r19(self):
        site, tokens = "sass/site.scss", "../webapp/src/styles/tokens.css"
        has = "webapp/src/styles/tokens.css has"
        cases = [
            ("drifted copy", lambda t: t.replace(site, "--bg: #f6f5f2", "--bg: #f6f5f3"), f"--bg of @mixin app-light is #f6f5f3, {has} #f6f5f2"),
            ("the app changed", lambda t: t.replace(tokens, "--bg: #f6f5f2", "--bg: #f6f5f1"), f"--bg of @mixin app-light is #f6f5f2, {has} #f6f5f1"),
            ("not a token", lambda t: t.replace(site, "@mixin app-dark { ", "@mixin app-dark { --nope: red; "), "--nope of @mixin app-dark is not a token"),
            ("mixin missing", lambda t: t.replace(site, "@mixin app-base", "@mixin app-other"), "no @mixin app-base"),
            ("no tokens.css", lambda t: t.remove(tokens), "which does not exist"),
        ]
        for name, mutate, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R19", site, fragment)
        with self.subTest("case and spacing differ"):
            self.setUp()
            self.tree.replace(site, "--bg: #0e0d0b;", "--bg:#0E0D0B;")
            self.assertEqual(self.run_rules(["R19"]), [])
        with self.subTest("the app has a token the site does not copy"):
            self.setUp()
            self.tree.replace(tokens, "--surface: #17140f;", "--surface: #17140f;\n  --surface-9: #000;")
            self.assertEqual(self.run_rules(["R19"]), [])

    def test_r20(self):
        self.tree.write("adr/0001-x.md", "# ADR-0001\n")
        self.assertFires("R20", SYSTEM_DECISIONS, "ADR-0001 is also adr/0001-x.md")
        with self.subTest("a number only the unpublished home holds passes"):
            self.setUp()
            self.tree.write("adr/0099-x.md", "# ADR-0099\n")
            self.assertEqual(self.run_rules(["R20"]), [])

    def test_r21(self):
        self.tree.write("adr/0099-x.md", "# ADR-0099\n\nRelated: ADR-0100, [ADR-0001](#adr-0001)\n")
        self.assertFires("R21", "adr/0099-x.md", "ADR-0099 cites ADR-0100:")
        with self.subTest("a published record citing a higher number"):
            self.setUp()
            self.tree.replace(SYSTEM_DECISIONS, RECORD_LEAD, RECORD_LEAD + " See ADR-0042.")
            self.assertFires("R21", SYSTEM_DECISIONS, "cites ADR-0042")
        with self.subTest("citing only lower numbers passes"):
            self.setUp()
            self.tree.write("adr/0099-x.md", "# ADR-0099\n\nRelated: ADR-0001\n")
            self.assertEqual(self.run_rules(["R21"]), [])

    def test_r11(self):
        story = "content/concepts/overview.md"
        for word in ("TODO", "TBD", "Lorem ipsum"):
            with self.subTest(word):
                self.setUp()
                self.tree.replace(story, "- one point", f"- one point {word}")
                self.assertFires("R11", story, "placeholder")
        with self.subTest("the lead too"):
            self.setUp()
            self.tree.replace(story, LEAD, 'description = "A lead sentence that says TODO and is long."')
            self.assertFires("R11", story, "placeholder")
        with self.subTest("the text of a record"):
            self.setUp()
            self.tree.replace(FUNCTIONAL, "Why it is a requirement", "TODO: why it is a requirement")
            self.assertFires("R11", FUNCTIONAL, "placeholder")
        for key in ("given", "when", "then"):
            with self.subTest(f"a criterion's {key}"):
                self.setUp()
                self.tree.replace(FUNCTIONAL, f'{key} = "', f'{key} = "TBD ')
                self.assertFires("R11", FUNCTIONAL, "placeholder")
        with self.subTest("a record's area"):
            self.setUp()
            self.tree.replace(FUNCTIONAL, 'area = "report"', 'area = "TBD"')
            self.assertFires("R11", FUNCTIONAL, "placeholder")
        with self.subTest("a criterion that names an identifier in code"):
            self.setUp()
            self.tree.replace(FUNCTIONAL, 'then = "it exits zero"', 'then = "`context.TODO` is never called"')
            self.assertEqual(self.run_rules(["R11"]), [])
        with self.subTest("a criterion that says what a release never says"):
            self.setUp()
            self.tree.replace(FUNCTIONAL, 'then = "it exits zero"', 'then = "it is reverse-engineered"')
            self.assertFires("R11", FUNCTIONAL, "a release page never says")
        for name, text in (
            ("the old wording", "The requirements are reverse-engineered."),
            ("the old wording, capitalised", "Reverse-Engineered from the code."),
            ("the old chip", "A page that is not yet reviewed."),
        ):
            with self.subTest(name):
                self.setUp()
                self.tree.replace(story, "- one point", f"- one point\n\n{text}")
                self.assertFires("R11", story, "a release page never says")
        for name, call, shown in (
            ("a deep block", '{% <deep title="More"> %}\nText.\n{% </deep> %}', "{% <deep"),
            ("the closing tag of a deep block", "{% </deep> %}", "{% </deep"),
            ("a takeaways block", "{% <takeaways> %}\n- one\n{% </takeaways> %}", "{% <takeaways"),
            ("a callout", '{% <callout kind="note"> %}\nA note.\n{% </callout> %}', "{% <callout"),
            ("a call without a space", '{%<callout kind="note">%}', "{%<callout"),
        ):
            with self.subTest(f"{name} is a component that is gone"):
                self.setUp()
                self.tree.replace(story, "- one point", f"- one point\n\n{call}")
                self.assertFires("R11", story, f"calls '{shown}', a component that is gone")
        with self.subTest("a call that is gone, inside inline code or a fence, is quoted"):
            self.setUp()
            self.tree.replace(story, "- one point", "- one point\n\nThe call `{% <deep title=\"x\"> %}` is gone.\n\n```\n{% <callout> %}\n```\n")
            self.assertEqual(self.run_rules(["R11"]), [])
        with self.subTest("DevLab's components are no call that is gone"):
            self.setUp()
            self.tree.replace(story, "- one point", '- one point\n\n{% <devlab.callout type="info" title="Note"> %}\nA note.\n{% </devlab.callout> %}\n\n{% <devlab.details summary="More"> %}\nText.\n{% </devlab.details> %}')
            self.assertEqual(self.run_rules(["R11"]), [])
        with self.subTest("a word that merely contains one"):
            self.setUp()
            self.tree.replace(story, "- one point", "- the tbdx, mastodon and dolorem words")
            self.assertEqual(self.run_rules(["R11"]), [])
        with self.subTest("an identifier in code"):
            self.setUp()
            self.tree.replace(story, "- one point", "- forbidigo bans `context.TODO`\n\n```go\nctx := context.TODO()\n```\n")
            self.assertEqual(self.run_rules(["R11"]), [])

    def test_r12(self):
        story = "content/concepts/overview.md"
        cases = [
            ("a source line in the body", lambda t: t.replace(story, "- one point", "- one point, see cli/run.go:42 for it"), story, "run.go:42' refers to a line of source"),
            ("a line anchor", lambda t: t.replace(story, "- one point", "- one point, see cli/run.go#L10 for it"), story, "run.go#L10'"),
            ("a line anchor in a link", lambda t: t.replace(story, "- one point", f"- [x]({REPO}cli/run.go#L10-L12)"), story, "run.go#L10'"),
            ("a source line in inline code", lambda t: t.replace(story, "- one point", "- one point, see `cli/run.go:42` for it"), story, "run.go:42'"),
            ("a source line in the title", lambda t: t.replace(story, 'title = "A title"', 'title = "Why run.go:7"'), story, "run.go:7'"),
            ("a source line in the lead", lambda t: t.replace(story, LEAD, 'description = "The lead points at check.py:12 for the rule."'), story, "check.py:12'"),
            ("a source line in a criterion", lambda t: t.replace(FUNCTIONAL, 'then = "it exits zero"', 'then = "it exits as run.go:3 does"'), FUNCTIONAL, "run.go:3'"),
            ("a source line in an element", lambda t: t.replace(VIEW, 'role = "Tests"', 'role = "Tests, see x.yaml:9"'), VIEW, "x.yaml:9'"),
            ("a fenced go block", lambda t: t.replace(story, "- one point", "- one point\n\n```go\nfmt.Println()\n```\n"), story, "a fenced go block is only allowed on the code pages"),
            ("a fenced proto block", lambda t: t.replace(story, "- one point", "- one point\n\n```proto highlight\nmessage A {}\n```\n"), story, "a fenced proto block"),
            ("a fenced Go block, upper case", lambda t: t.replace(story, "- one point", "- one point\n\n~~~Go\nfmt.Println()\n~~~\n"), story, "a fenced go block"),
            ("a fenced go block with Zola's comma annotations", lambda t: t.replace(story, "- one point", "- one point\n\n```go,linenos\nfmt.Println()\n```\n"), story, "a fenced go block"),
            ("a fenced go block with hl_lines", lambda t: t.replace(story, "- one point", "- one point\n\n```go,hl_lines=2\nfmt.Println()\n```\n"), story, "a fenced go block"),
            ("a fenced golang block", lambda t: t.replace(story, "- one point", "- one point\n\n```golang\nfmt.Println()\n```\n"), story, "a fenced go block"),
            ("a fenced protobuf block", lambda t: t.replace(story, "- one point", "- one point\n\n```protobuf\nmessage A {}\n```\n"), story, "a fenced proto block"),
            ("a line anchor on a Makefile", lambda t: t.replace(story, "- one point", "- See https://github.com/raitonbl/sauron/blob/main/cli/Makefile#L12 here."), story, "Makefile#L12'"),
            ("a line anchor on a Dockerfile", lambda t: t.replace(story, "- one point", "- see cli/Dockerfile#L3 for it"), story, "Dockerfile#L3'"),
            ("a source line in a Makefile", lambda t: t.replace(story, "- one point", "- see the Makefile:12 for it"), story, "Makefile:12'"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R12", file, fragment)
        for ext in ("go", "proto", "mod", "puml", "py", "scss", "html", "toml", "yaml", "yml", "json", "md"):
            with self.subTest(f"extension {ext}"):
                self.setUp()
                self.tree.replace(story, "- one point", f"- one point, see x.{ext}:3")
                self.assertFires("R12", story, f"x.{ext}:3'")
        passes = [
            ("a scenario id", "- the scenario release.feature:5 runs"),
            ("a file and a heading anchor", "- see README.md#some-heading and cli/run.go"),
            ("a port", "- served at localhost:8080 and a.example:80"),
            ("a line reference in a fenced block that is not go or proto", "- one point\n\n```text\nrun.go:42\n```\n"),
            ("a fenced block of another language", "- one point\n\n```yaml\nkey: value\n```\n"),
            ("a fenced block with no language", "- one point\n\n```\nplain\n```\n"),
        ]
        for name, text in passes:
            with self.subTest(name):
                self.setUp()
                self.tree.replace(story, "- one point", text)
                self.assertEqual(self.run_rules(["R12"]), [])
        with self.subTest("a fenced go and proto block on a code page"):
            self.setUp()
            self.tree.write(PLUGIN_SDK, page_of(body=PROSE + "```go\nfmt.Println()\n```\n```proto\nmessage A {}\n```\n"))
            self.assertEqual(self.run_rules(["R12"]), [])
        with self.subTest("a fenced go block is refused on a page that is not a code page"):
            self.setUp()
            self.tree.write("content/extend/building-a-plugin.md", page_of(body=PROSE + "```go\nfmt.Println()\n```\n"))
            self.assertFires("R12", "content/extend/building-a-plugin.md", "a fenced go block is only allowed on the code pages")
            self.setUp()
            self.tree.write("content/reference/extension.md", page_of(body=PROSE + "```go\nfmt.Println()\n```\n"))
            self.assertFires("R12", "content/reference/extension.md", "a fenced go block is only allowed on the code pages")
        with self.subTest("a source line is still refused on a code page"):
            self.setUp()
            self.tree.write(PLUGIN_SDK, page_of(body=PROSE + "See run.go:3.\n"))
            self.assertFires("R12", PLUGIN_SDK, "run.go:3'")

    def test_r13(self):
        index = "content/reference/_index.md"
        containers = "content/concepts/architecture/_index.md"
        root = "content/_index.md"
        cases = [
            # a card section has exactly its keys
            ("an [extra] table", index, lambda t: t.write(index, card("Reference").rstrip("\n").removesuffix("+++") + '[extra]\nkind = "concept"\n+++\n'), "'extra' is not allowed in a card section"),
            ("a key a card section has not", index, lambda t: t.replace(index, "weight = 1", 'weight = 1\ncolour = "red"'), "'colour' is not allowed in a card section: it has exactly title, description, weight, sort_by, template, page_template"),
            ("page_template on a card sub-section", "content/concepts/architecture/_index.md", lambda t: t.replace("content/concepts/architecture/_index.md", "weight = 1", 'weight = 1\npage_template = "doc-page.html"'), "'page_template' is not allowed in a card section"),
            ("a draft flag", index, lambda t: t.replace(index, "weight = 1", "weight = 1\ndraft = true"), "'draft' is not allowed in a card section"),
            ("render, which is gone", index, lambda t: t.replace(index, "weight = 1", "weight = 1\nrender = false"), "'render' is not allowed in a card section"),
            ("no description", index, lambda t: t.replace(index, f'description = "{CARD_LEAD}"\n', ""), "'description' is missing"),
            ("a short description", index, lambda t: t.replace(index, CARD_LEAD, "Too short."), "the description of a card section must be 20 to 240 characters"),
            ("a long description", index, lambda t: t.replace(index, CARD_LEAD, "word " * 60), "the description of a card section must be 20 to 240 characters"),
            ("no weight", index, lambda t: t.replace(index, "weight = 1\n", ""), "'weight' is missing"),
            ("no sort_by", index, lambda t: t.replace(index, 'sort_by = "weight"\n', ""), "'sort_by' is missing"),
            ("a sort_by other than weight", index, lambda t: t.replace(index, 'sort_by = "weight"', 'sort_by = "title"'), 'sort_by must be "weight"'),
            # a section sets docs.html; a collection root also doc-page.html
            ("no template", index, lambda t: t.replace(index, 'template = "docs.html"\n', ""), "'template' is missing"),
            ("another template", index, lambda t: t.replace(index, 'template = "docs.html"', 'template = "section.html"'), 'template must be "docs.html"'),
            ("no page_template on a collection root", index, lambda t: t.replace(index, 'page_template = "doc-page.html"\n', ""), "'page_template' is missing"),
            ("another page_template on a collection root", index, lambda t: t.replace(index, 'page_template = "doc-page.html"', 'page_template = "page.html"'), 'page_template must be "doc-page.html"'),
            ("page_template on a sub-section", containers, lambda t: t.replace(containers, "weight = 1", 'weight = 1\npage_template = "doc-page.html"'), "'page_template' is not allowed in a card section"),
            ("no template on a sub-section", containers, lambda t: t.replace(containers, 'template = "docs.html"\n', ""), "'template' is missing"),
            # a section with a body is a page: its keys are R1's, its template is R13's
            ("a section with a body sets no template", SYSTEM_DECISIONS, lambda t: t.replace(SYSTEM_DECISIONS, 'template = "docs.html"\n', ""), "'template' is missing"),
            ("a section with a body has another template", SYSTEM_DECISIONS, lambda t: t.replace(SYSTEM_DECISIONS, 'template = "docs.html"', 'template = "page.html"'), 'template must be "docs.html"'),
            ("page_template on a section with a body below a collection root", SYSTEM_DECISIONS, lambda t: t.replace(SYSTEM_DECISIONS, "weight = 1", 'weight = 1\npage_template = "doc-page.html"'), "page_template is only allowed on the root of a collection"),
            # no page shares its path with a section
            ("a page beside a section of one URL", "content/reference/_index.md", lambda t: t.write("content/reference.md", page_of()), "reference.md shares its path with this section"),
            ("a container page beside its section", f"{CLI_WORKFLOWS}/_index.md", lambda t: t.write(f"{CLI_WORKFLOWS}.md", page_of()), "sauron-cli.md shares its path with this section"),
            # the root is the landing alone
            ("a template on the root", root, lambda t: t.replace(root, 'sort_by = "weight"', 'sort_by = "weight"\ntemplate = "landing.html"'), "'template' is not allowed in the root _index.md"),
            ("a weight on the root", root, lambda t: t.replace(root, 'sort_by = "weight"', 'sort_by = "weight"\nweight = 1'), "'weight' is not allowed in the root _index.md"),
            ("no sort_by on the root", root, lambda t: t.replace(root, 'sort_by = "weight"\n', ""), "'sort_by' is missing"),
            ("a kind on the root", root, lambda t: t.replace(root, "[extra.devlab.home]", '[extra]\nkind = "concept"\n\n[extra.devlab.home]'), "extra.kind is not allowed in the root _index.md"),
            ("another table of extra.devlab on the root", root, lambda t: t.replace(root, "[extra.devlab.home]", "[extra.devlab.footer]\nnote = \"x\"\n\n[extra.devlab.home]"), "extra.devlab.footer is not allowed in the root _index.md"),
            ("no landing on the root", root, lambda t: t.write(root, ROOT[: ROOT.index("\n[extra.devlab.home]")] + "+++\n"), "extra.devlab.home is missing"),
            ("a body on the root", root, lambda t: t.write(root, ROOT + "Some text.\n"), "the root _index.md must have no body"),
            ("a landing item that is no @/ path", root, lambda t: t.replace(root, "@/reference/commands.md", "reference/commands.md"), "landing item reference/commands.md: a path is @/ and a file of content/"),
            ("a landing item that names no file", root, lambda t: t.replace(root, "@/reference/commands.md", "@/reference/nowhere.md"), "landing item @/reference/nowhere.md"),
            # config.toml registers the collections
            ("a directory that is not registered", "config.toml", lambda t: t.replace("config.toml", '[extra.devlab.collections.reference]\nsection = "reference/_index.md"\n', ""), "reference is a top-level directory of content/: register it in [extra.devlab.collections.reference]"),
            ("a collection with no directory", "config.toml", lambda t: t.replace("config.toml", "[extra.devlab.navigation]", '[extra.devlab.collections.ghost]\nsection = "ghost/_index.md"\n[extra.devlab.navigation]'), "[extra.devlab.collections.ghost] names no top-level directory"),
            ("a collection that names another section", "config.toml", lambda t: t.replace("config.toml", 'section = "reference/_index.md"', 'section = "reference/commands.md"'), '[extra.devlab.collections.reference] needs section = "reference/_index.md"'),
            ("a directory with no _index.md", "content/extra", lambda t: t.write("content/extra/page.md", page_of()), "extra/_index.md is missing"),
            ("a collection that is not linked", "config.toml", lambda t: t.replace("config.toml", '{ collection = "reference" }, ', ""), "collection reference is linked 0 times"),
            ("a collection linked twice", "config.toml", lambda t: t.replace("config.toml", '{ collection = "reference" }, ', '{ collection = "reference" }, { collection = "reference" }, '), "collection reference is linked 2 times"),
            ("a link to a collection that is not registered", "config.toml", lambda t: t.replace("config.toml", '{ collection = "reference" }, ', '{ collection = "reference" }, { collection = "ghost" }, '), "the navigation links 'ghost'"),
            ("no Home first", "config.toml", lambda t: t.replace("config.toml", '{ name = "Home", path = "/" }, ', ""), "the first navigation link is Home"),
        ]
        for name, file, mutate, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R13", file, fragment)
        with self.subTest("a card section and a section with a body are both sections"):
            self.setUp()
            self.assertEqual(self.run_rules(["R13"]), [])
        with self.subTest("a section fault is reported by R13 only, once"):
            self.setUp()
            self.tree.replace(index, 'sort_by = "weight"', 'sort_by = "title"\ncolour = "red"')
            self.tree.replace(index, 'template = "docs.html"', 'template = "section.html"')
            self.assertEqual(self.run_rules(["R1"]), [])
            self.assertEqual(len(self.run_rules(["R13"])), 3)
        with self.subTest("a whitespace-only body is no body: the section stays a card"):
            self.setUp()
            self.tree.write(index, card("Reference") + "\n  \n")
            self.assertEqual(self.run_rules(["R13"]), [])
        for name, file, rules, fragment in (
            ("on a collection root", index, ["R13"], "'aliases' is not allowed in a card section"),
            ("on a card sub-section", "content/concepts/architecture/_index.md", ["R13"], "'aliases' is not allowed in a card section"),
            ("on a section with a body", SYSTEM_DECISIONS, ["R1"], "unknown front matter key 'aliases'"),
            ("on the root", root, ["R13"], "'aliases' is not allowed in the root _index.md"),
        ):
            with self.subTest(f"aliases is refused {name}"):
                self.setUp()
                self.tree.replace(file, "weight = 1" if file != root else 'sort_by = "weight"', ("weight = 1" if file != root else 'sort_by = "weight"') + '\naliases = ["x/"]')
                self.assertFires(rules[0], file, fragment)
        with self.subTest("a section of a sub-directory needs no registration"):
            self.setUp()
            self.assertEqual(self.run_rules(["R13"]), [])
        with self.subTest("a site with no config.toml has no collections to check"):
            self.setUp()
            self.tree.remove("config.toml")
            self.assertEqual(self.run_rules(["R13"]), [])
        with self.subTest("a landing item may carry an anchor"):
            self.setUp()
            self.tree.replace(root, "@/reference/commands.md", "@/reference/commands.md#start")
            self.assertEqual(self.run_rules(["R13"]), [])

    def test_r14(self):
        story = "content/concepts/overview.md"
        guide = "content/reference/commands.md"
        short = "Only a few words here.\n"
        with self.subTest("a short body"):
            self.setUp()
            self.tree.replace(story, PROSE, short)
            self.assertFires("R14", story, "the body has")
        with self.subTest("an empty body"):
            self.setUp()
            self.tree.write(guide, page_of(body=""))
            self.assertFires("R14", guide, "the body has 0 words")
        with self.subTest("headings and component tags do not count"):
            self.setUp()
            padding = "# " + "word " * 30 + '\n{{ <ref id="ADR-0001" /> }}\n{% <devlab.callout type="info" extra="' + "word " * 30 + '"> %}\n{% </devlab.callout> %}\n'
            self.tree.write(guide, page_of(body=short + padding))
            self.assertFires("R14", guide, "the body has 5 words")
        with self.subTest("an HTML comment does not count"):
            self.setUp()
            self.tree.write(guide, page_of(body="## Heading\n\n<!-- " + "word " * 25 + "-->\n<!--\n" + "word " * 25 + "\n-->\n" + short))
            self.assertFires("R14", guide, "the body has 5 words")
        with self.subTest("a bullet inside a block component counts"):
            self.setUp()
            self.tree.write(guide, page_of(body=f"{short}{TAKEAWAYS}"))
            self.assertFires("R14", guide, "the body has 7 words")
        with self.subTest("a draft is exempt"):
            self.setUp()
            self.tree.write(guide, page('kind = "concept"\naudience = ["developer"]', top="draft = true", body=""))
            self.assertEqual(self.run_rules(["R14"]), [])
        with self.subTest("a page that says draft = false is not exempt"):
            self.setUp()
            self.tree.write(guide, page('kind = "concept"\naudience = ["developer"]', top="draft = false", body=short))
            self.assertFires("R14", guide, "the body has")
        with self.subTest("twenty words pass"):
            self.setUp()
            self.tree.write(guide, page_of(body=" ".join(["word"] * 20) + "\n"))
            self.assertEqual(self.run_rules(["R14"]), [])
        with self.subTest("nineteen words fail"):
            self.setUp()
            self.tree.write(guide, page_of(body=" ".join(["word"] * 19) + "\n"))
            self.assertFires("R14", guide, "the body has 19 words")
        with self.subTest("the root and a card section are not counted"):
            self.setUp()
            self.assertEqual(self.run_rules(["R14"]), [])
        with self.subTest("a section with a body is counted"):
            self.setUp()
            self.tree.write(f"{REQUIREMENTS}/_index.md", page_of(extra='listing = "requirements"', top=SECTION_TOP, body=short))
            self.assertFires("R14", f"{REQUIREMENTS}/_index.md", "the body has 5 words")
        with self.subTest("a feature with a short section"):
            self.setUp()
            self.tree.replace(FEATURE, FEATURE_TEXT, "Short.\n")
            self.assertFires("R14", FEATURE, "the section '## A record' has")
        with self.subTest("a record with a short section"):
            self.setUp()
            self.tree.replace(FUNCTIONAL, "Why it is a requirement, in plain words and a few of them more.\n", "")
            self.assertFires("R14", FUNCTIONAL, "the section '## A record' has 14 words")
        with self.subTest("a record page that opens with a short paragraph"):
            self.setUp()
            self.tree.replace(FUNCTIONAL, f"{PROSE}## A record", "Read it.\n\n## A record")
            self.assertFires("R14", FUNCTIONAL, "the paragraph before the first record has 2 words")
        with self.subTest("a record page that opens with no paragraph"):
            self.setUp()
            self.tree.replace(THREATS, f"{PROSE}## A record {{#thr-001}}", "## A record {#thr-001}")
            self.assertFires("R14", THREATS, "the paragraph before the first record has 0 words")
        with self.subTest("the sections of an adr count their headings' text"):
            self.setUp()
            self.assertEqual(self.run_rules(["R14"]), [])

    def test_r15(self):
        story = "content/concepts/overview.md"
        contract = f"{REPO}plugin-sdk/extension.proto"
        refused = "is a link into the repository"
        cases = [
            ("a link to a Go file", lambda t: t.replace(VIEW, MARK, f"See [x]({REPO}cli/internal/run.go) and {MARK}"), VIEW, f"cli/internal/run.go {refused}"),
            ("a link to a Go file, with an anchor", lambda t: t.replace(VIEW, MARK, f"See [x]({REPO}cli/run.go#symbol) and {MARK}"), VIEW, f"cli/run.go#symbol {refused}"),
            ("a link to a test file", lambda t: t.replace(VIEW, MARK, f"See [x]({REPO}cli/run_test.go) and {MARK}"), VIEW, f"cli/run_test.go {refused}"),
            ("a link to a package directory", lambda t: t.replace(VIEW, MARK, f"See [x](https://github.com/raitonbl/sauron/tree/main/cli/internal) and {MARK}"), VIEW, f"cli/internal {refused}"),
            ("a link to a fixture", lambda t: t.replace(VIEW, MARK, f"See [x]({REPO}integration-test/testdata/a.feature) and {MARK}"), VIEW, f"a.feature {refused}"),
            ("a link to a Markdown file", lambda t: t.replace(story, "- one point", f"- [x]({REPO}docs/notes.md)"), story, f"docs/notes.md {refused}"),
            ("a link to a Markdown file, with an anchor", lambda t: t.replace(story, "- one point", f"- [x]({REPO}docs/notes.md#a-heading)"), story, f"docs/notes.md#a-heading {refused}"),
            ("a link to a Markdown file on a requirement page", lambda t: t.replace(FUNCTIONAL, "Why it is a requirement", f"[x]({REPO}cli/notes.md) is why it is a requirement"), FUNCTIONAL, f"cli/notes.md {refused}"),
            ("a link to a Markdown file on a feature", lambda t: t.replace(FEATURE, "See ", f"See [x]({REPO}notes.md) and "), FEATURE, f"notes.md {refused}"),
            ("a link to a Markdown file on a page of architecture/", lambda t: t.write("content/concepts/architecture/containers.md", page_of(body=PROSE + f"[x]({REPO}cli/notes.md#a)\n")), "content/concepts/architecture/containers.md", f"cli/notes.md#a {refused}"),
            ("a link to a Markdown file on Decisions", lambda t: t.write(SYSTEM_DECISIONS, page_of(body=PROSE + f"[x]({REPO}notes.md)\n")), SYSTEM_DECISIONS, f"notes.md {refused}"),
            ("a link to a Markdown file in a container's section", lambda t: t.write(f"{CLI_WORKFLOWS}/_index.md", page_of(body=PROSE + f"[x]({REPO}notes.md)\n")), f"{CLI_WORKFLOWS}/_index.md", f"notes.md {refused}"),
            ("a repository link that is no file", lambda t: t.replace(story, "- one point", "- [x](https://github.com/raitonbl/sauron/issues)"), story, f"issues {refused}"),
            ("a repository link over http", lambda t: t.replace(story, "- one point", "- [x](http://github.com/raitonbl/sauron/blob/main/cli/notes.md)"), story, f"cli/notes.md {refused}"),
            ("a repository link on www.github.com", lambda t: t.replace(story, "- one point", "- [x](https://www.github.com/raitonbl/sauron/blob/main/cli/notes.md)"), story, f"cli/notes.md {refused}"),
            ("a repository link on raw.githubusercontent.com", lambda t: t.replace(story, "- one point", "- [x](https://raw.githubusercontent.com/raitonbl/sauron/main/cli/notes.md)"), story, f"cli/notes.md {refused}"),
            ("the clone address of the repository", lambda t: t.replace(story, "- one point", "- [x](https://github.com/raitonbl/sauron.git)"), story, refused),
            ("a repository link in a reference definition", lambda t: t.replace(story, "- one point", f"- [x][n]\n\n[n]: {REPO}cli/notes.md"), story, f"cli/notes.md {refused}"),
            ("a repository link in an HTML anchor", lambda t: t.replace(story, "- one point", f'- <a href="{REPO}cli/notes.md">x</a>'), story, f"cli/notes.md {refused}"),
            ("a repository link written with an entity", lambda t: t.replace(story, "- one point", "- [x](https&#58;//github.com/raitonbl/sauron/blob/main/cli/notes.md)"), story, f"cli/notes.md {refused}"),
            ("the .proto contract on another ref", lambda t: t.replace(PLUGIN_CONTRACT, contract, "https://github.com/raitonbl/sauron/blob/v9/plugin-sdk/extension.proto"), PLUGIN_CONTRACT, f"blob/v9/plugin-sdk/extension.proto {refused}"),
            ("a repository link on the plugin contract page that ends in .proto but is no file", lambda t: t.replace(PLUGIN_CONTRACT, contract, "https://github.com/raitonbl/sauron/issues?q=x.proto"), PLUGIN_CONTRACT, f"issues?q=x.proto {refused}"),
            ("a Markdown file whose query ends in .proto", lambda t: t.replace(PLUGIN_CONTRACT, contract, f"{REPO}AGENTS.md?x=.proto"), PLUGIN_CONTRACT, f"AGENTS.md?x=.proto {refused}"),
            ("the .proto contract on www.github.com", lambda t: t.replace(PLUGIN_CONTRACT, contract, "https://www.github.com/raitonbl/sauron/blob/main/plugin-sdk/extension.proto"), PLUGIN_CONTRACT, f"plugin-sdk/extension.proto {refused}"),
            ("the address of the repository alone", lambda t: t.replace(story, "- one point", "- [x](https://github.com/raitonbl/sauron)"), story, f"https://github.com/raitonbl/sauron {refused}"),
            ("a repository link in a for-engineers block", lambda t: t.replace(story, "- one point", f'- one\n\n{{% <devlab.details summary="For engineers: x"> %}}\n[x]({REPO}notes.md)\n{{% </devlab.details> %}}\n'), story, f"notes.md {refused}"),
            ("a repository link in a details block", lambda t: t.replace(story, "- one point", f'- one\n\n{{% <devlab.details summary="Source"> %}}\n[x]({REPO}notes.md)\n{{% </devlab.details> %}}\n'), story, f"notes.md {refused}"),
            ("a repository link in a front matter string", lambda t: t.replace(VIEW, 'details = "Go, one binary."', f'details = "Go, one binary, see {REPO}notes.md."'), VIEW, f"notes.md {refused}"),
            ("a .proto link on another page", lambda t: t.replace(story, "- one point", f"- [x]({contract})"), story, f"plugin-sdk/extension.proto {refused}"),
            ("a .proto link on a code page that is not the contract", lambda t: t.write(PLUGIN_SDK, page_of(body=PROSE + f"[x]({contract})\n")), PLUGIN_SDK, f"plugin-sdk/extension.proto {refused}"),
            ("a Markdown link on the plugin contract page", lambda t: t.replace(PLUGIN_CONTRACT, contract, f"{REPO}docs/notes.md"), PLUGIN_CONTRACT, f"docs/notes.md {refused}"),
            ("a link to a Go file on the plugin contract page", lambda t: t.replace(PLUGIN_CONTRACT, contract, f"{REPO}cli/run.go"), PLUGIN_CONTRACT, f"cli/run.go {refused}"),
            ("an advisory form on another page", lambda t: t.replace(story, "- one point", f"- [x]({ADVISORY})"), story, f"security/advisories/new {refused}"),
            ("another repository link on Reporting", lambda t: t.replace(REPORTING, "takes a report", f"takes a report, [x]({REPO}notes.md)"), REPORTING, f"notes.md {refused}"),
            ("the advisory form on the plugin contract page", lambda t: t.replace(PLUGIN_CONTRACT, "is the wire", f"is the wire, [x]({ADVISORY})"), PLUGIN_CONTRACT, f"security/advisories/new {refused}"),
            # code
            ("a Go file named in the body", lambda t: t.replace(story, "- one point", "- see secret_mask.go for it"), story, "'secret_mask.go' names code"),
            ("a Go file named in inline code", lambda t: t.replace(story, "- one point", "- see `secret_mask.go` for it"), story, "'secret_mask.go' names code"),
            ("a test function named in the body", lambda t: t.replace(story, "- one point", "- TestSecretMask checks it"), story, "'TestSecretMask' names code"),
            ("a Go file named in the title", lambda t: t.replace(story, 'title = "A title"', 'title = "About run.go"'), story, "'run.go' names code"),
            ("a Go file named in the lead", lambda t: t.replace(story, LEAD, 'description = "The lead says registry.go is where it sits."'), story, "'registry.go' names code"),
            ("a Go file named in a criterion's when", lambda t: t.replace(FUNCTIONAL, 'when = "`sauron run` ends"', 'when = "main.go runs"'), FUNCTIONAL, "'main.go' names code"),
            ("a test function named in a criterion's then", lambda t: t.replace(FUNCTIONAL, 'then = "it exits zero"', 'then = "TestRun passes"'), FUNCTIONAL, "'TestRun' names code"),
            ("a Go file named in an element's details", lambda t: t.replace(VIEW, 'details = "Go, one binary."', 'details = "Built in main.go."'), VIEW, "'main.go' names code"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R15", file, fragment)
        named = "names a file of the repository"
        words = [
            ("README in the body", story, "- one point", "- one point, see the README"),
            ("README in lower case", story, "- one point", "- one point, see the readme"),
            ("README in the plural", story, "- one point", "- one point, see the READMEs"),
            ("CONSTITUTION in the body", story, "- one point", "- one point, the CONSTITUTION says"),
            ("CONSTITUTION in mixed case", story, "- one point", "- one point, the Constitution says"),
            ("CONSTITUTION in lower case", story, "- one point", "- one point, the constitution says"),
            ("a file name that holds the word", story, "- one point", "- one point, see cli/README.md"),
            ("the word in a heading", story, "- one point", "- one point\n\n## The README\n\nText.\n"),
            ("the word in a table", story, "- one point", "- one point\n\n| A | B |\n|---|---|\n| the CONSTITUTION | x |\n"),
            ("the word in a link's text", story, "- one point", "- [the README](@/reference/commands.md)"),
            ("the word in a for-engineers block", story, "- one point", '- one\n\n{% <devlab.details summary="For engineers: x"> %}\nSee the CLI README.\n{% </devlab.details> %}\n'),
            ("the word in a callout", story, "- one point", '- one\n\n{% <devlab.callout type="info" title="Note"> %}\nThe README.\n{% </devlab.callout> %}\n'),
            ("the word in the title", story, 'title = "A title"', 'title = "The README"'),
            ("the word in the lead", story, LEAD, 'description = "A lead sentence that sends the reader to the CONSTITUTION."'),
            ("the word in a record's text", FUNCTIONAL, "Why it is a requirement", "Why it is a requirement, says the README, and"),
            ("the word in a record's key", FUNCTIONAL, 'area = "report"', 'area = "the README"'),
            ("the word in a criterion", FUNCTIONAL, 'then = "it exits zero"', 'then = "it exits as the README says"'),
            ("the word in an element's role", VIEW, 'role = "Tests"', 'role = "Tests, as the CONSTITUTION says"'),
            ("the word in an element's details", VIEW, 'details = "Go, one binary."', 'details = "Go, one binary, see the README."'),
            ("the word in an adr", SYSTEM_DECISIONS, "### Context\n\n", "### Context\n\nThe CONSTITUTION gives the rule. "),
            ("the word on a code page", PLUGIN_CONTRACT, "is the wire", "is the wire, said the README"),
            ("the word written with an entity", story, "- one point", "- one point, the READ&#77;E file"),
            ("the word split by a tag", story, "- one point", "- one point, the READ<span></span>ME file"),
            ("the word split by a soft hyphen", story, "- one point", "- one point, the CONSTI&shy;TUTION says"),
            ("DECISIONS.md named", story, "- one point", "- one point, see DECISIONS.md"),
            ("ARCHITECTURE.md named", story, "- one point", "- one point, see ARCHITECTURE.md"),
        ]
        self.assertCases("R15", [(name, file, old, named, new) for name, file, old, new in words])
        passes = [
            ("a package and a type named", "- the `plugin` package and its Registry type, not a file"),
            ("a word that merely looks like one", "- the Test plan, a Tester, a go command and a .go suffix"),
            ("words that merely look like the two", "- a read me note, a constituent and a readable page"),
            ("a Go file in a fenced block", "- one point\n\n```text\nsecret_mask.go TestSecretMask\n```\n"),
            ("the words in a fenced block", "- one point\n\n```text\nsee the README and the CONSTITUTION\n```\n"),
            ("the words in a tilde fence of a language", "- one point\n\n~~~yaml\nreadme: true\n~~~\n"),
            ("the address of the site, which is no repository", "- [x](https://example.github.io/sauron/reference/)"),
            ("a link to a page of the site", "- [x](@/reference/commands.md)"),
            ("Decisions and architecture said in prose", "- the Decisions page records the architecture"),
        ]
        for name, text in passes:
            with self.subTest(name):
                self.setUp()
                self.tree.replace(story, "- one point", text)
                self.assertEqual(self.run_rules(["R15"]), [])
        with self.subTest("the valid tree keeps its two links into the repository"):
            self.setUp()
            self.assertIn(contract, self.tree.read(PLUGIN_CONTRACT))
            self.assertIn(ADVISORY, self.tree.read(REPORTING))
            self.assertEqual(self.run_rules(["R15"]), [])
        with self.subTest("the .proto link of the plugin contract may carry an anchor or name another .proto file"):
            self.setUp()
            self.tree.replace(PLUGIN_CONTRACT, contract, f"{contract}#a-message")
            self.assertEqual(self.run_rules(["R15"]), [])
            self.tree.replace(PLUGIN_CONTRACT, f"{contract}#a-message", f"{REPO}plugin-sdk/api/other.proto")
            self.assertEqual(self.run_rules(["R15"]), [])
        with self.subTest("the advisory form may carry a query"):
            self.setUp()
            self.tree.replace(REPORTING, ADVISORY, f"{ADVISORY}?x=1")
            self.assertEqual(self.run_rules(["R15"]), [])
        with self.subTest("a Go file is named on a code page"):
            self.setUp()
            self.tree.write(PLUGIN_SDK, page_of(body=PROSE + "Write main.go and run TestMain.\n```go\nfmt.Println()\n```\n"))
            self.assertEqual(self.run_rules(["R15"]), [])
        with self.subTest("a Go file is still named on a page of the old content/extend/"):
            self.setUp()
            self.tree.write("content/extend/building-a-plugin.md", page_of(body=PROSE + "Write main.go.\n"))
            self.assertFires("R15", "content/extend/building-a-plugin.md", "'main.go' names code")
        with self.subTest("the words are refused on a code page too"):
            self.setUp()
            self.tree.write(PLUGIN_SDK, page_of(body=PROSE + "See the README.\n"))
            self.assertFires("R15", PLUGIN_SDK, named)
        with self.subTest("a link to a Go file is still refused on a code page"):
            self.setUp()
            self.tree.write(PLUGIN_SDK, page_of(body=PROSE + f"[x]({REPO}cli/run.go)\n"))
            self.assertFires("R15", PLUGIN_SDK, f"cli/run.go {refused}")
        with self.subTest("each line that names a file is a finding"):
            self.setUp()
            self.tree.replace(story, "- one point", "- the README\n- the CONSTITUTION\n- neither")
            lines = [line for line in self.run_rules(["R15"]) if line.startswith(f"R15 {story}:")]
            self.assertEqual(len(lines), 2, lines)
            self.assertIn("'README'", lines[0])
            self.assertIn("'CONSTITUTION'", lines[1])

    def test_r16(self):
        nfr = QUALITY_ATTRIBUTES
        constraint = CONSTRAINTS
        first = 'id = "REQ-F-001.1"\ngiven = "a feature file whose scenario passes"\n'
        cases = [
            ("no criteria", FUNCTIONAL, criteria("REQ-F-001", 1, 2), "REQ-F-001: needs 1+ [[extra.records.criteria]] tables", ""),
            ("no criteria on a quality attribute", nfr, criteria("NFR-SEC-001", 1), "NFR-SEC-001: needs 1+ [[extra.records.criteria]] tables", ""),
            ("no criteria on a constraint", constraint, criteria("NFR-PRT-001", 1), "NFR-PRT-001: needs 1+ [[extra.records.criteria]] tables", ""),
            ("an empty list of criteria", FUNCTIONAL, criteria("REQ-F-001", 1, 2), "REQ-F-001: needs 1+ [[extra.records.criteria]] tables", "criteria = []\n"),
            ("criteria that are not tables", FUNCTIONAL, criteria("REQ-F-001", 1, 2), "REQ-F-001: criteria must be an array of tables", "criteria = [1]\n"),
            ("no given", FUNCTIONAL, 'given = "a feature file whose scenario passes"\n', "criterion REQ-F-001.1: 'given' must be a non-empty string", ""),
            ("no when", FUNCTIONAL, 'when = "`sauron run` ends"\n', "criterion REQ-F-001.1: 'when' must be a non-empty string", ""),
            ("no then", FUNCTIONAL, 'then = "it exits zero"\n', "criterion REQ-F-001.1: 'then' must be a non-empty string", ""),
            ("an empty then", FUNCTIONAL, 'then = "it exits zero"', "criterion REQ-F-001.1: 'then' must be a non-empty string", 'then = ""'),
            ("a blank then", FUNCTIONAL, 'then = "it exits zero"', "criterion REQ-F-001.1: 'then' must be a non-empty string", 'then = "  "'),
            ("a then that is a list", FUNCTIONAL, 'then = "it exits zero"', "criterion REQ-F-001.1: 'then' must be a non-empty string", 'then = ["it exits zero"]'),
            ("a given that is a number", FUNCTIONAL, 'given = "a feature file whose scenario passes"', "criterion REQ-F-001.1: 'given' must be a non-empty string", "given = 3"),
            ("no id", FUNCTIONAL, 'id = "REQ-F-001.1"\n', "criterion #1: 'id' must be a non-empty string", ""),
            ("a fifth key", FUNCTIONAL, 'then = "it exits zero"', "criterion REQ-F-001.1: unknown key 'checked_by'", 'then = "it exits zero"\nchecked_by = "a case"'),
            ("a name key", FUNCTIONAL, 'then = "it exits zero"', "criterion REQ-F-001.1: unknown key 'name'", 'then = "it exits zero"\nname = "Exit"'),
            ("id is not the first key", FUNCTIONAL, first, "criterion REQ-F-001.1: 'id' is its first key", 'given = "a feature file whose scenario passes"\nid = "REQ-F-001.1"\n'),
            ("the id of another requirement", FUNCTIONAL, 'id = "REQ-F-001.2"', "criterion NFR-SEC-001.2: id must be REQ-F-001.<n>", 'id = "NFR-SEC-001.2"'),
            ("an id that is the requirement's own", FUNCTIONAL, 'id = "REQ-F-001.2"', "criterion REQ-F-001: id must be REQ-F-001.<n>", 'id = "REQ-F-001"'),
            ("an id with a leading zero", FUNCTIONAL, 'id = "REQ-F-001.2"', "criterion REQ-F-001.02: id must be REQ-F-001.<n>", 'id = "REQ-F-001.02"'),
            ("an id with the number zero", FUNCTIONAL, 'id = "REQ-F-001.1"', "criterion REQ-F-001.0: id must be REQ-F-001.<n>", 'id = "REQ-F-001.0"'),
            ("numbers that do not increase", FUNCTIONAL, 'id = "REQ-F-001.1"', "criterion REQ-F-001.2: its number must be above the previous criterion's", 'id = "REQ-F-001.3"'),
            ("numbers that repeat", FUNCTIONAL, 'id = "REQ-F-001.2"', "criterion REQ-F-001.1: its number must be above the previous criterion's", 'id = "REQ-F-001.1"'),
            ("an id of a constraint's criterion that is another's", constraint, 'id = "NFR-PRT-001.1"', "criterion NFR-SEC-001.1: id must be NFR-PRT-001.<n>", 'id = "NFR-SEC-001.1"'),
        ]
        self.assertCases("R16", cases)
        with self.subTest("a criterion of the second record is judged against its own requirement"):
            self.setUp()
            self.tree.write(
                FUNCTIONAL,
                record(
                    "requirement",
                    requirement_record("REQ-F-001", "a", 1) + requirement_record("REQ-F-002", "b", 1).replace("REQ-F-002.1", "REQ-F-001.1"),
                    body=PROSE + record_section("REQ-F-001") + record_section("REQ-F-002"),
                ),
            )
            self.assertFires("R16", FUNCTIONAL, "criterion REQ-F-001.1: id must be REQ-F-002.<n>")
        for name, old, new in (
            ("a gap in the numbers is allowed", 'id = "REQ-F-001.2"', 'id = "REQ-F-001.9"'),
            ("a criterion carries markdown and a period inside a sentence", 'then = "it exits zero"', 'then = "it prints `a.b` and exits zero"'),
            ("a status and a case are no business of R16", 'area = "report"', 'area = "report"\nstatus = "verified"\ncases = []'),
        ):
            self.assertPasses("R16", name, FUNCTIONAL, old, new)
        with self.subTest("the numbers need not start at one"):
            self.setUp()
            self.tree.replace(FUNCTIONAL, 'id = "REQ-F-001.1"', 'id = "REQ-F-001.5"')
            self.tree.replace(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "REQ-F-001.6"')
            self.assertEqual(self.run_rules(["R16"]), [])
        with self.subTest("only a requirement is checked"):
            self.setUp()
            self.tree.replace(THREATS, 'status = "mitigated"', 'status = "mitigated"\n' + criteria("THR-001", 1))
            self.assertEqual(self.run_rules(["R16"]), [])

    def test_r17(self):
        story = "content/concepts/overview.md"
        cases = [
            ("a takeaways block on a view", lambda t: t.replace(VIEW, "See [the commands]", TAKEAWAYS + "See [the commands]"), VIEW, "no takeaways block"),
            ("a Legend heading", lambda t: t.replace(VIEW, "See [the commands]", "## Legend\n\nBoxes.\n\nSee [the commands]"), VIEW, "no 'Legend' heading"),
            ("a Relationships heading", lambda t: t.replace(VIEW, "See [the commands]", "### relationships\n\nSee [the commands]"), VIEW, "no 'relationships' heading"),
            ("a Notes heading", lambda t: t.replace(VIEW, "See [the commands]", "## Notes ##\n\nSee [the commands]"), VIEW, "no 'Notes' heading"),
            ("a Zoom heading", lambda t: t.replace(VIEW, "See [the commands]", "## Zoom\n\nSee [the commands]"), VIEW, "no 'Zoom' heading"),
            ("a From | To table", lambda t: t.replace(VIEW, "See [the commands]", "| From | To | Label |\n|---|---|---|\n| a | b | c |\n\nSee [the commands]"), VIEW, "no From | To table"),
            ("a From | To table without outer pipes", lambda t: t.replace(VIEW, "See [the commands]", "From | To\n--- | ---\na | b\n\nSee [the commands]"), VIEW, "no From | To table"),
            ("an element ID in the body", lambda t: t.replace(story, "- one point", "- one point about ctx.sauron"), story, "'ctx.sauron' is an element ID"),
            ("an element ID in the title", lambda t: t.replace(story, 'title = "A title"', 'title = "About cmp.host.registry"'), story, "'cmp.host.registry' is an element ID"),
            ("an element ID in the lead", lambda t: t.replace(story, LEAD, 'description = "The lead says ctr.cli is where it runs."'), story, "'ctr.cli' is an element ID"),
            ("an element ID in the body of a view", lambda t: t.replace(VIEW, "See [the commands]", "Also ctx.operator.\n\nSee [the commands]"), VIEW, "'ctx.operator' is an element ID"),
            ("an element ID in the body of a record page", lambda t: t.replace(FUNCTIONAL, "Why it is a requirement", "Why ctx.sauron is a requirement"), FUNCTIONAL, "'ctx.sauron' is an element ID"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R17", file, fragment)
        passes = [
            ("an element ID in a ref", story, "- one point {{ <ref id=\"ctx.sauron\" /> }} and {{ <ref id='cmp.host.registry' /> }}"),
            ("a Notes heading on a concept page", story, "- one point\n\n## Notes\n\nText.\n"),
            ("a From | To table on a concept page", story, "- one point\n\n| From | To |\n|---|---|\n| a | b |\n"),
            ("a name that is no element ID", story, "- one point about ctx.Done, ctx_cancel and the ctx package"),
        ]
        for name, file, text in passes:
            with self.subTest(name):
                self.setUp()
                self.tree.replace(file, "- one point", text)
                self.assertEqual(self.run_rules(["R17"]), [])
        with self.subTest("a view's headings and table headers that only look alike pass"):
            self.setUp()
            self.tree.replace(VIEW, "See [the commands]", "## Elements\n\n| Element | Type | Role | Details |\n|---|---|---|---|\n\n## Notation\n\nSee [the commands]")
            self.assertEqual(self.run_rules(["R17"]), [])
        with self.subTest("a container page is its section's _index.md, a view page like any other"):
            self.setUp()
            section_file = f"{CLI_WORKFLOWS}/_index.md"
            self.tree.write(section_file, record("view", 'view = "c2"\ndiagram = "c1-context"', top=SECTION_TOP, body=PROSE + "## Legend\n\nBoxes.\n"))
            self.assertFires("R17", section_file, "no 'Legend' heading")
            self.tree.write(section_file, record("view", 'view = "c2"\ndiagram = "c1-context"', top=SECTION_TOP, body=PROSE + TAKEAWAYS))
            self.assertFires("R17", section_file, "no takeaways block")
            self.tree.write(section_file, record("view", 'view = "c2"\ndiagram = "c1-context"', top=SECTION_TOP, body=PROSE + "Also ctx.sauron.\n"))
            self.assertFires("R17", section_file, "'ctx.sauron' is an element ID")
        with self.subTest("a Legend heading in a fenced block passes"):
            self.setUp()
            self.tree.replace(VIEW, "See [the commands]", "```text\n## Legend\n```\n\nSee [the commands]")
            self.assertEqual(self.run_rules(["R17"]), [])

    def test_r22(self):
        cases = [
            ("name differs from the folder", SKILL_MD, f"name: {skill.NAME}", "is not the folder's name", "name: other"),
            ("description too long", SKILL_MD, "Does one thing.", "characters: under 1024", "x" * 1024),
            ("angle brackets in the frontmatter", SKILL_MD, "Does one thing.", "holds no < or >", "Does <one> thing."),
            ("no metadata", SKILL_MD, "metadata:\n  mcp-server: sauron\n", "no metadata:", ""),
            ("no frontmatter", SKILL_MD, "---\nname", "opens with a frontmatter", "name"),
            ("a link to no file", SKILL_MD, "references/guide.md", "references/nowhere.md names no file", "references/nowhere.md"),
            ("an example file that does not exist", SKILL_GUIDE, "example-project/index.yaml", "names no file", "example-project/values.yaml"),
            ("an MCP tool the binary lacks", SKILL_GUIDE, "`list_projects`", "`list_widgets` is no MCP tool", "`list_widgets`"),
            ("a typed feature file", SKILL_GUIDE, "# Guide", "types no feature file", "# Guide\n\n```gherkin\nFeature: x\n```"),
            ("a body too long", SKILL_MD, "# Skill", "words: under 5000", "# Skill\n" + "word " * 5000),
        ]
        self.assertCases("R22", cases)
        with self.subTest("a README.md"):
            self.setUp()
            self.tree.write(f"{SKILL_DIR}/README.md", "# x\n")
            self.assertFires("R22", f"{SKILL_DIR}/README.md", "holds no README.md")
        with self.subTest("a reserved word in the folder's name"):
            self.setUp()
            self.tree.write("skill/claude-x/SKILL.md", SKILL_FRONT.replace(skill.NAME, "claude-x"))
            self.assertFires("R22", "skill/claude-x", "neither claude nor anthropic")
        with self.subTest("a link to a missing page of the site"):
            self.setUp()
            self.tree.replace(SKILL_GUIDE, "/concepts/overview/", "/nowhere/")
            self.assertFires("R18", f"docs/{SKILL_GUIDE}", "names no page of content/")
        with self.subTest("the built zip passes"):
            self.setUp()
            skill.build(self.docs)
            self.assertEqual(self.run_rules(["R22"]), [])
        with self.subTest("a zip of another version"):
            self.setUp()
            skill.build(self.docs)
            self.tree.replace("../cli/package.json", '"1.0.0"', '"1.1.0"')
            self.assertFires("R22", f"static/skills/{skill.NAME}.zip", "metadata.version is 1.0.0, not cli/package.json's 1.1.0")
        with self.subTest("a zip with a README.md"):
            self.setUp()
            out = skill.build(self.docs)
            with zipfile.ZipFile(out, "a") as z:
                z.writestr(f"{skill.NAME}/README.md", "x")
            self.assertFires("R22", f"static/skills/{skill.NAME}.zip", "holds no README.md")
        with self.subTest("a tree with no skill passes"):
            self.setUp()
            self.tree.remove(SKILL_MD)
            self.tree.remove(SKILL_GUIDE)
            (self.docs / SKILL_DIR / "references").rmdir()
            (self.docs / SKILL_DIR).rmdir()
            (self.docs / "skill").rmdir()
            self.assertEqual(self.run_rules(["R22"]), [])

    def test_the_skill_zip_is_reproducible_and_stamped(self):
        first = skill.build(self.docs).read_bytes()
        self.assertEqual(skill.build(self.docs).read_bytes(), first)
        with zipfile.ZipFile(self.docs / skill.OUTPUT) as z:
            self.assertEqual(z.namelist(), sorted(z.namelist()))
            self.assertIn(f"{skill.NAME}/{skill.EXAMPLE_IN_SKILL}/index.yaml", z.namelist())
            self.assertIn('metadata:\n  version: "1.0.0"\n  mcp-server: sauron\n', z.read(f"{skill.NAME}/SKILL.md").decode())
            self.assertTrue(all(i.date_time == skill.EPOCH for i in z.infolist()))
        self.tree.write(f"{SKILL_DIR}/SKILL 2.md", "an iCloud copy")
        self.assertEqual(skill.build(self.docs).read_bytes(), first)
        with self.assertRaises(ValueError):
            skill.stamp("---\nname: x\n---\nbody\n", "1.0.0")

    def test_r18(self):
        guide = "content/reference/commands.md"
        # a link into the site, in the root README; the file R18 reads is its own
        def link(target):
            return lambda t: t.replace("../README.md", "are on the site.", f"are on the site, see [x]({SITE}{target}).")

        cases = [
            ("a link in docs/adr/ to a page that does not exist", lambda t: t.write("adr/0001-x.md", f"[x]({SITE}/nowhere/)\n"), "docs/adr/0001-x.md", f"{SITE}/nowhere/ names no page of content/"),
            ("a page that does not exist", link("/nowhere/"), "README.md", f"{SITE}/nowhere/ names no page of content/"),
            ("a page that is an old URL", link("/requirements/functional/req-f-001/"), "README.md", "names no page of content/"),
            ("an old URL of a moved page", link("/requirements/functional/"), "README.md", "names no page of content/"),
            ("a fragment on a card section", link("/reference/#nowhere"), "README.md", "reference/_index.md has no heading id, record, criterion or element ID nowhere"),
            ("a fragment on a section with a body that is no id", link("/specification/decisions/#nowhere"), "README.md", "has no heading id, record, criterion or element ID nowhere"),
            ("a fragment that is no id", link("/specification/requirements/functional/#nowhere"), "README.md", "has no heading id, record, criterion or element ID nowhere"),
            ("a heading that has no explicit id", link("/reference/commands/#some-heading"), "README.md", "has no heading id, record, criterion or element ID some-heading"),
            ("a record anchor in upper case", link("/specification/requirements/functional/#REQ-F-001"), "README.md", "ID REQ-F-001"),
            ("a criterion that does not exist", link("/specification/requirements/functional/#REQ-F-001.9"), "README.md", "ID REQ-F-001.9"),
            ("the old URL of Extend", link("/extend/"), "README.md", "names no page of content/"),
            ("the old URL of a page of Extend", link("/extend/plugin-contract/#protocol"), "README.md", "names no page of content/"),
            ("the old URL of Security", link("/security/"), "README.md", "names no page of content/"),
            ("the old URL of a page of Security", link("/security/threats/"), "README.md", "names no page of content/"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R18", file, fragment)
        self.tree.write(guide, page_of(body=PROSE + "## The guide {#the-guide}\n\nText.\n\n<a id=\"anchor\"></a>Text.\n"))
        for name, target in (
            ("the address of the site", ""),
            ("the address with a slash", "/"),
            ("a page", "/concepts/overview/"),
            ("a page without the trailing slash", "/concepts/overview"),
            ("a page and no fragment", "/specification/requirements/functional/"),
            ("a card section", "/reference/"),
            ("a card sub-section", "/concepts/architecture/"),
            ("a page of a card sub-section", "/concepts/architecture/system-context/"),
            ("the Security card sub-section", "/specification/security/"),
            ("a threat of Threats", "/specification/security/threats/#thr-001"),
            ("a control of Controls", "/specification/security/controls/#ctl-001"),
            ("a collection root", "/concepts/"),
            ("a section with a body", "/specification/requirements/"),
            ("a record of Decisions, a section with a body", "/specification/decisions/#adr-0001"),
            ("a feature of Features", "/specification/features/#feat-01"),
            ("an explicit heading id", "/reference/commands/#the-guide"),
            ("an inline anchor", "/reference/commands/#anchor"),
            ("a record anchor", "/specification/requirements/functional/#req-f-001"),
            ("a criterion anchor", "/specification/requirements/functional/#REQ-F-001.2"),
            ("an element ID", "/concepts/architecture/system-context/#ctx.sauron"),
            ("an adr of the other page", "/specification/decisions/sauron-cli/#adr-0002"),
        ):
            with self.subTest(f"{name} resolves"):
                self.setUp()
                self.tree.write(guide, page_of(body=PROSE + "## The guide {#the-guide}\n\nText.\n\n<a id=\"anchor\"></a>Text.\n"))
                link(target)(self.tree)
                self.assertEqual(self.run_rules(["R18"]), [])
        with self.subTest("a link followed by punctuation resolves"):
            self.setUp()
            self.tree.replace("../README.md", "are on the site.", f"are on the site (see {SITE}/concepts/overview/, {SITE}/concepts/overview/#nowhere.")
            self.assertFires("R18", "README.md", "overview.md has no heading id, record, criterion or element ID nowhere")
        for name in (n for n in check.SITE_LINKERS if "*" not in n):
            with self.subTest(f"{name} is read"):
                self.setUp()
                self.tree.write(f"../{name}", f"# T\n\n[x]({SITE}/nowhere/)\n")
                self.assertFires("R18", name, "names no page of content/")
        self.assertEqual(len(check.SITE_LINKERS), 16)  # thirteen files and the patterns docs/adr/*.md and the skill's two
        with self.subTest("a file that is not one of the thirteen is not read"):
            self.setUp()
            self.tree.write("../NOTES.md", f"[x]({SITE}/nowhere/)\n")
            self.tree.write("../docs/content-notes.md", f"[x]({SITE}/nowhere/)\n")
            self.assertEqual(self.run_rules(["R18"]), [])
        with self.subTest("another address is no link into the site"):
            self.setUp()
            self.tree.replace("../README.md", "are on the site.", "are on https://example.github.io/sauron-other/nowhere/ and https://other.example/sauron/nowhere/.")
            self.assertEqual(self.run_rules(["R18"]), [])
        with self.subTest("a site with no base_url has nothing to check"):
            self.setUp()
            self.tree.write("config.toml", '[extra]\ngithub = "https://github.com/raitonbl/sauron"\n')
            link("/nowhere/")(self.tree)
            self.assertEqual(self.run_rules(["R18"]), [])
        with self.subTest("a base_url with a slash at its end"):
            self.setUp()
            self.tree.write("config.toml", f'base_url = "{SITE}/"\n[extra]\ngithub = "https://github.com/raitonbl/sauron"\n')
            self.assertEqual(self.run_rules(["R18"]), [])
            link("/nowhere/")(self.tree)
            self.assertFires("R18", "README.md", "names no page")


class TestHelpers(unittest.TestCase):
    def test_headed_sections_split_at_one_level_outside_fences(self):
        body = "intro\n## A {#a}\n\nlead\n\n### Inner\n\ntext\n```\n## not a heading\n```\n## B ##\n\nlast\n"
        sections = check.headed_sections(body, 2)
        self.assertEqual([(s.title, s.id) for s in sections], [("A", "a"), ("B", None)])
        self.assertIn("### Inner", sections[0].text)
        self.assertIn("## not a heading", sections[0].text)
        self.assertEqual(sections[1].text, "last")
        self.assertEqual([s.title for s in check.headed_sections(sections[0].text, 3)], ["Inner"])
        self.assertEqual(check.headed_sections("no heading\n", 2), [])

    def test_a_lead_is_the_first_block_when_it_is_a_paragraph(self):
        self.assertEqual(check.lead("One line\nand two.\n\nThen more."), "One line and two.")
        for block in ("- a list", "1. a list", "| a | b |", "> quoted", "### heading", "```\ncode\n```", '{% <devlab.callout type="tip"> %}', ""):
            with self.subTest(block):
                self.assertEqual(check.lead(block), "")

    def test_heading_ids_find_explicit_ids_and_inline_anchors_outside_fences(self):
        body = '# T {#top}\n## No id\n### Deep {#deep}\n<a id="mark"></a>text\n```\n## Fenced {#fenced}\n```\n'
        self.assertEqual(check.heading_ids(body), {"top", "deep", "mark"})

    def test_a_page_is_a_page_or_a_section_with_a_body(self):
        def page_at(path, body=""):
            return check.Page(file=f"content/{path}", path=path, body=body)

        self.assertTrue(page_at("reference/commands.md").is_page)
        self.assertTrue(page_at("specification/decisions/_index.md", "Text.\n").is_page)
        self.assertFalse(page_at("reference/_index.md", "\n \n").is_page)
        self.assertTrue(page_at("reference/_index.md").is_card)
        self.assertFalse(page_at("_index.md", "Text.\n").is_page)
        self.assertTrue(page_at("_index.md").is_root)
        self.assertFalse(page_at("_index.md").is_section)

    def test_a_url_is_the_path_without_the_index(self):
        for path, url in (("_index.md", ""), ("reference/_index.md", "reference"), ("reference/commands.md", "reference/commands")):
            with self.subTest(path):
                self.assertEqual(check.url_of(check.Page(file=path, path=path)), url)

    def test_the_order_of_ids_is_scheme_then_number(self):
        self.assertLess(check.id_order("NFR-MNT-001"), check.id_order("NFR-OBS-001"))
        self.assertLess(check.id_order("ADR-0002"), check.id_order("ADR-0010"))
        self.assertLess(check.id_order("REQ-F-009"), check.id_order("REQ-F-010"))
        self.assertIsNone(check.id_order("ctx.operator"))


class TestCommand(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.tree = Tree(Path(self._tmp.name) / "docs")
        patcher = mock.patch.object(check, "ROOT", Path(self._tmp.name) / "docs")
        patcher.start()
        self.addCleanup(patcher.stop)

    def main(self, *args):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = check.main(list(args))
        return code, out.getvalue()

    def test_a_valid_tree_exits_0_silently(self):
        self.assertEqual(self.main(), (0, ""))

    def test_a_violation_is_printed_as_rule_file_message_and_exits_1(self):
        self.tree.replace("content/concepts/overview.md", "- one point", "- TODO")
        code, out = self.main()
        self.assertEqual(code, 1)
        self.assertRegex(out, r"^R11 content/concepts/overview\.md: .*TODO")

    def test_a_violation_of_r18_names_the_file_of_the_repository(self):
        self.tree.write("../cli/README.md", f"[x]({SITE}/nowhere/)\n")
        code, out = self.main("--only", "R18")
        self.assertEqual(code, 1)
        self.assertRegex(out, r"^R18 cli/README\.md: ")

    def test_only_runs_the_named_rules(self):
        self.tree.replace("content/concepts/overview.md", "- one point", "- TODO")
        self.assertEqual(self.main("--only", "R7,R12")[0], 0)
        self.assertEqual(self.main("--only", "R11")[0], 1)

    def test_only_rejects_an_unknown_rule(self):
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as raised:
            self.main("--only", "R23")
        self.assertEqual(raised.exception.code, 2)

    def test_only_accepts_the_last_rules(self):
        self.assertEqual(self.main("--only", "R12,R13,R14,R15,R16,R17,R18,R19,R20,R21,R22"), (0, ""))

    def test_there_are_twenty_two_rules(self):
        self.assertEqual(list(check.RULES), [f"R{i}" for i in range(1, 23)])

    def test_only_r4_needs_complete(self):
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as raised:
            self.main("--only", "R4")
        self.assertEqual(raised.exception.code, 2)
        self.assertEqual(self.main("--only", "R4", "--complete"), (0, ""))

    def test_list_ids_prints_records_criteria_features_and_elements_one_per_line(self):
        code, out = self.main("--list-ids")
        self.assertEqual(code, 0)
        self.assertEqual(
            sorted(out.split()),
            sorted([
                "REQ-F-001", "REQ-F-001.1", "REQ-F-001.2", "NFR-SEC-001", "NFR-SEC-001.1", "NFR-PRT-001", "NFR-PRT-001.1",
                "FEAT-01", "ADR-0001", "ADR-0002", "THR-001", "THR-002", "CTL-001", "ctx.operator", "ctx.sauron", "cmp.run.pipeline",
            ]),
        )

    def test_list_ids_prints_no_test_case_and_each_criterion_once(self):
        ids = self.main("--list-ids")[1].split()
        self.assertEqual([i for i in ids if i.startswith("ITC-")], [])
        self.assertEqual(len(ids), len(set(ids)))

    def test_list_ids_prints_the_records_of_a_page_in_the_order_of_the_page(self):
        self.tree.write(THREATS, threat_page("THR-001", "THR-004"))
        ids = self.main("--list-ids")[1].split()
        self.assertEqual([i for i in ids if i.startswith("THR-")], ["THR-001", "THR-004"])

    def test_list_ids_repeats_a_duplicate_criterion_so_uniq_finds_it(self):
        self.tree.replace(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "REQ-F-001.1"')
        self.assertEqual(self.main("--list-ids")[1].split().count("REQ-F-001.1"), 2)

    def test_list_ids_repeats_a_duplicate_so_uniq_finds_it(self):
        self.tree.replace(THREATS, 'id = "THR-002"', 'id = "THR-001"')
        self.assertEqual(self.main("--list-ids")[1].split().count("THR-001"), 2)

    def test_list_ids_repeats_an_adr_on_both_pages_so_uniq_finds_it(self):
        self.tree.write(DESIGN_DECISIONS, adr_page("ADR-0001", elements='["cmp.run.pipeline"]'))
        self.assertEqual(self.main("--list-ids")[1].split().count("ADR-0001"), 2)

    def test_complete_turns_on_r4(self):
        self.tree.replace(FEATURE, f"requirements = {ALL_REQUIREMENTS}", 'requirements = ["NFR-SEC-001", "NFR-PRT-001"]')
        self.tree.replace(FEATURE, '"REQ-F-001.1", ', "")
        self.assertEqual(self.main()[0], 0)
        code, out = self.main("--complete")
        self.assertEqual(code, 1)
        self.assertRegex(out, r"^R4 content/specification/requirements/functional\.md: ")


if __name__ == "__main__":
    unittest.main()
