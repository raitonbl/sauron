"""Tests of check.py: a small valid tree is built in a temporary directory, and each case breaks it in one
way and asserts that the rule fires (and that the valid tree passes every rule)."""

import contextlib
import io
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.dont_write_bytecode = True  # keeps __pycache__ out of the tree
sys.path.insert(0, str(Path(__file__).resolve().parent))
import check  # noqa: E402

LEAD = 'description = "A lead sentence long enough to satisfy the schema."'
SITE = "https://example.github.io/sauron"
REPO = "https://github.com/Delfimarime/sauron/blob/main/"
RECORD_LEAD = "The record says what it decides or requires in one paragraph of plain words."


# 28 words: a page needs 20 outside headings and component tags (R14)
PROSE = (
    "This page says what the tool does, for whom and why, in plain sentences that a reader can follow "
    "without opening any other page of the site first.\n"
)


def page(extra: str, top: str = "", body: str = "", weight: bool = True) -> str:
    return f'+++\ntitle = "A title"\n{LEAD}\n{"weight = 1" if weight else ""}\n{top}\n[extra]\n{extra}\n+++\n{body}'


def narrative(level: str = "reference", body: str = PROSE, extra: str = "", top: str = "") -> str:
    return page(f'kind = "narrative"\naudience = ["developer"]\nlevel = "{level}"\n{extra}', top=top, body=body)


def record(kind: str, extra: str, top: str = "", body: str = PROSE) -> str:
    """A page of any kind but a narrative; a record page's extra holds its [[extra.records]] tables."""
    return page(f'kind = "{kind}"\naudience = ["developer"]\nlevel = "detail"\n{extra}', top, body)


def section(title: str, first_page: str) -> str:
    return f'+++\ntitle = "{title}"\nweight = 1\nsort_by = "weight"\nrender = false\nredirect_to = "{first_page}"\n+++\n'


def record_section(record_id: str, title: str = "A record", lead: str = RECORD_LEAD, text: str = PROSE) -> str:
    """`## <title> {#<id>}`, the lead, then text; an ADR's text is its four headings."""
    return f"## {title} {{#{record_id.lower()}}}\n\n{lead}\n\n{text}\n"


ADR_TEXT = "".join(f"### {h}\n\n{PROSE}\n" for h in check.ADR_HEADINGS)
TAKEAWAYS = "{% <takeaways> %}\n- one point\n{% </takeaways> %}\n"
ELEMENTS = (
    '[[extra.elements]]\nid = "ctx.operator"\nname = "Operator"\ntype = "Person"\nrole = "Runs scenarios"\n'
    '[[extra.elements]]\nid = "ctx.sauron"\nname = "Sauron"\ntype = "System"\nrole = "Tests"\n'
    'details = "Go, one binary."\nsource = "README.md#some-heading"\n'
)
CLI_WORKFLOWS = "content/architecture/containers/sauron-cli"
FUNCTIONAL = "content/requirements/functional.md"
QUALITY_ATTRIBUTES = "content/requirements/quality-attributes.md"
CONSTRAINTS = "content/requirements/constraints.md"
THREATS = "content/security/threats.md"
CONTROLS = "content/security/controls.md"
SYSTEM_DECISIONS = "content/decisions/system.md"
DESIGN_DECISIONS = f"{CLI_WORKFLOWS}/design-decisions.md"
FEATURE = "content/features/feat-01.md"
VIEW = "content/architecture/context.md"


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
        f'[[extra.records]]\nid = "{adr_id}"\nstatus = "accepted"\ndate = 2026-01-11\ndated_by = "commit"\n'
        f'rules = ["README.md#some-heading"]\nrequirements = ["REQ-F-001"]\nelements = {elements}\n{extra}'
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


def feature_page(extra: str = "", requirements: str = ALL_REQUIREMENTS, elements: str = '["ctx.operator"]') -> str:
    return record(
        "feature",
        f'id = "FEAT-01"\nacceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]\nrequirements = {requirements}\nelements = {elements}\n{extra}',
        top='slug = "run"',
        body=PROSE + TAKEAWAYS + 'See {{ <ref id="ADR-0001" /> }} and {{ <ref id="ctx.sauron" /> }}.\n',
    )


# A tree that passes every rule, including R4 of --complete.
VALID = {
    "config.toml": f'base_url = "{SITE}"\n[extra]\ngithub = "https://github.com/Delfimarime/sauron"\nproduct_version = "0.0.1"\n',
    "../cli/package.json": '{\n  "name": "sauron",\n  "version": "0.0.1"\n}\n',
    "../README.md": "# Title\n\n## Some heading\n\n```\n# not a heading\n```\n\n## Some heading\n\n"
    f"The [functional requirements]({SITE}/requirements/functional/#req-f-001) are on the site.\n",
    "content/_index.md": '+++\ntitle = "Sauron"\n' + LEAD + '\ntemplate = "landing.html"\n[extra]\nkind = "narrative"\n'
    'audience = ["developer"]\nlevel = "reference"\n+++\n' + PROSE,
    "content/story.md": narrative("detail", PROSE + TAKEAWAYS),
    "content/requirements/_index.md": section("Requirements", "requirements/catalogue/"),
    "content/requirements/catalogue.md": narrative(extra='listing = "requirements"'),
    FUNCTIONAL: requirement_page("REQ-F-001", "report", 1, 2, priority="must", top='aliases = ["requirements/functional/req-f-001/"]'),
    QUALITY_ATTRIBUTES: requirement_page("NFR-SEC-001", "secrets", 1),
    CONSTRAINTS: requirement_page("NFR-PRT-001", "platforms", 1),
    "content/use/_index.md": section("Use", "use/commands/"),
    "content/use/commands.md": narrative(body=PROSE + "[A page](../../diagrams/c1-context.svg).\n"),
    "static/diagrams/c1-context.svg": "<svg/>\n",
    "content/features/_index.md": section("Features", "features/run/"),
    FEATURE: feature_page(),
    "content/decisions/_index.md": section("Decisions", "decisions/system/"),
    SYSTEM_DECISIONS: adr_page("ADR-0001"),
    DESIGN_DECISIONS: adr_page("ADR-0002", elements='["cmp.run.pipeline"]'),
    f"{CLI_WORKFLOWS}/running-a-book.md": record(
        "view",
        'view = "c3"\ndiagram = "c1-context"\n[[extra.elements]]\nid = "cmp.run.pipeline"\nname = "Pipeline"\n'
        'type = "Component"\nrole = "Runs"\n',
    ),
    "content/security/_index.md": section("Security", "security/threat-model/"),
    "content/security/known-gaps.md": narrative(body=PROSE + "Known: THR-002 is not mitigated.\n"),
    THREATS: threat_page(),
    CONTROLS: record("control", CONTROL, body=PROSE + record_section("CTL-001")),
    "content/architecture/_index.md": section("Architecture", "architecture/context/"),
    VIEW: record(
        "view",
        'view = "c1"\ndiagram = "c1-context"\n' + ELEMENTS,
        body=PROSE + '{{ <diagram src="c1-context" alt="Context" /> }}\n'
        + f"See [the readme]({REPO}README.md#some-heading).\n",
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
        self.assertEqual(self.run_rules(), [])

    def test_r1(self):
        catalogue = "content/requirements/catalogue.md"
        control_record = 'id = "CTL-001"\nstatus = "implemented"'
        self.assertCases("R1", [
            ("no front matter", FEATURE, None, "no front matter", None),
            ("unknown top-level key", FEATURE, "slug = ", "unknown front matter key 'colour'", 'colour = "red"\nslug = '),
            ("unknown extra key", FEATURE, 'id = "FEAT-01"', "unknown extra key 'colour'", 'id = "FEAT-01"\ncolour = "red"'),
            ("missing required key", FEATURE, 'id = "FEAT-01"\n', "extra.id is required", ""),
            ("bad audience", FEATURE, '["developer"]', "audience must be a list of", '["developer", "boss"]'),
            ("an audience Sauron does not have", FEATURE, '["developer"]', "audience must be a list of", '["scenario-author"]'),
            ("bad level", FEATURE, 'level = "detail"', "level must be one of", 'level = "deep"'),
            ("bad kind", FEATURE, 'kind = "feature"', "kind must be one of", 'kind = "page"'),
            ("the decision kind is gone", FEATURE, 'kind = "feature"', "kind must be one of", 'kind = "decision"'),
            ("short lead", FEATURE, LEAD, "description (the lead) must be 20 to 240", 'description = "Too short"'),
            ("feature without slug", FEATURE, 'slug = "run"\n', "slug is required for a feature", ""),
            ("a slug on a record page", FUNCTIONAL, "weight = 1", "slug is only allowed on a feature", 'weight = 1\nslug = "x"'),
            ("page without weight", FEATURE, "weight = 1", "weight is required", ""),
            ("sort_by on a page", FEATURE, "weight = 1", "only allowed in a section _index.md", 'weight = 1\nsort_by = "weight"'),
            ("draft that is not a flag", FEATURE, "weight = 1", "draft must be true or false", 'weight = 1\ndraft = "yes"'),
            ("render on a page", FEATURE, "weight = 1", "render is only allowed in a section _index.md", "weight = 1\nrender = false"),
            ("redirect_to on a page", FEATURE, "weight = 1", "redirect_to is only allowed in a section _index.md", 'weight = 1\nredirect_to = "x/"'),
            ("an unlisted listing", catalogue, 'listing = "requirements"', "listing must be one of", 'listing = "tests"'),
            ("listing on a feature", FEATURE, 'level = "detail"', "unknown extra key 'listing'", 'level = "detail"\nlisting = "requirements"'),
            # links are keys of a feature or of a record, never taxonomies
            ("taxonomies on a feature", FEATURE, "[extra]", "[taxonomies] is refused", '[taxonomies]\nelements = ["ctx.sauron"]\n[extra]'),
            ("taxonomies on a record page", FUNCTIONAL, "[extra]", "[taxonomies] is refused", '[taxonomies]\nelements = ["ctx.sauron"]\n[extra]'),
            ("taxonomies on a narrative", catalogue, "[extra]", "[taxonomies] is refused", "[taxonomies]\n[extra]"),
            ("feature without requirements", FEATURE, f"requirements = {ALL_REQUIREMENTS}\n", "extra.requirements is required for kind feature", ""),
            ("feature with an empty requirements list", FEATURE, f"requirements = {ALL_REQUIREMENTS}", "extra.requirements needs 1+ IDs", "requirements = []"),
            ("feature whose requirements are not a list", FEATURE, f"requirements = {ALL_REQUIREMENTS}", "extra.requirements must be a list of IDs", 'requirements = "REQ-F-001"'),
            ("feature without elements", FEATURE, 'elements = ["ctx.operator"]\n', "extra.elements is required for kind feature", ""),
            ("feature with an empty elements list", FEATURE, 'elements = ["ctx.operator"]', "extra.elements needs 1+ IDs", "elements = []"),
            ("a feature accepts a list", FEATURE, 'acceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]', "extra.acceptance must be a list of criterion IDs", 'acceptance = "REQ-F-001.1"'),
            ("a feature accepts strings", FEATURE, 'acceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]', "extra.acceptance must be a list of criterion IDs", "acceptance = [1]"),
            ("a feature holds no records", FEATURE, 'id = "FEAT-01"', "unknown extra key 'records' for kind feature", 'id = "FEAT-01"\n' + requirement_record("REQ-F-009", "x", 1) + "[extra.x]\n"),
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
            ("an adr record keeps reviewed", SYSTEM_DECISIONS, 'dated_by = "commit"', "record ADR-0001: unknown key 'reviewed'", 'dated_by = "commit"\nreviewed = false'),
            ("records on a narrative", catalogue, 'listing = "requirements"', "unknown extra key 'records' for kind narrative", 'listing = "requirements"\n[[extra.records]]\nid = "X"'),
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
            # aliases are a top key
            ("aliases that are not a list", FUNCTIONAL, 'aliases = ["requirements/functional/req-f-001/"]', "aliases must be a list of paths", 'aliases = "requirements/functional/req-f-001/"'),
            ("an alias without a trailing slash", FUNCTIONAL, 'aliases = ["requirements/functional/req-f-001/"]', "must end in / and not start with /", 'aliases = ["requirements/functional/req-f-001"]'),
            ("an alias with a leading slash", FUNCTIONAL, 'aliases = ["requirements/functional/req-f-001/"]', "must end in / and not start with /", 'aliases = ["/requirements/functional/req-f-001/"]'),
            ("an alias that is a page's URL", FUNCTIONAL, 'aliases = ["requirements/functional/req-f-001/"]', "is the URL of the page content/story.md", 'aliases = ["story/"]'),
            ("aliases are not an extra key", FEATURE, 'id = "FEAT-01"', "unknown extra key 'aliases' for kind feature", 'id = "FEAT-01"\naliases = ["x/"]'),
            # views and their elements
            ("view without elements", VIEW, ELEMENTS, "defines its elements", ""),
            ("element missing a key", VIEW, 'name = "Operator"\n', "element ctx.operator: 'name' must be a non-empty string", ""),
            ("element unknown key", VIEW, 'type = "Person"', "element ctx.operator: unknown key 'colour'", 'type = "Person"\ncolour = "red"'),
            ("element without a role", VIEW, 'role = "Runs scenarios"\n', "element ctx.operator: 'role' must be a non-empty string", ""),
            ("element keeps does", VIEW, 'role = "Runs scenarios"', "element ctx.operator: 'does' is refused", 'role = "Runs scenarios"\ndoes = "Runs"'),
            ("element keeps technology", VIEW, 'type = "Person"', "element ctx.operator: 'technology' is refused", 'type = "Person"\ntechnology = "Go"'),
            ("element details that is not a string", VIEW, 'details = "Go, one binary."', "element ctx.sauron: 'details' must be a string", "details = 3"),
            ("element page that does not exist", VIEW, 'details = "Go, one binary."', "element ctx.sauron: page architecture/nowhere.md is not a page under content/", 'details = "Go, one binary."\npage = "architecture/nowhere.md"'),
            ("element page with an anchor that does not exist", VIEW, 'details = "Go, one binary."', "element ctx.sauron: page story.md has no heading id, record, criterion or element ID nowhere", 'details = "Go, one binary."\npage = "story.md#nowhere"'),
        ])
        self.assertPasses("R1", "draft = false is a flag", FEATURE, "weight = 1", "weight = 1\ndraft = false")
        self.assertPasses("R1", "the threats listing is known", catalogue, 'listing = "requirements"', 'listing = "threats"')
        self.assertPasses("R1", "optional ratings are known", THREATS, 'status = "accepted-gap"', 'status = "accepted-gap"\nlikelihood = "high"\nimpact = "low"')
        with self.subTest("a view that is no element page may define none"):
            self.setUp()
            self.tree.write("content/architecture/containers/sauron-cli.md", record("view", 'view = "c2"\ndiagram = "c1-context"'))
            self.assertEqual(self.run_rules(["R1"]), [])
        with self.subTest("an element names a page of the site with or without an anchor"):
            self.setUp()
            self.tree.write("content/architecture/containers/sauron-cli.md", record("view", 'view = "c2"\ndiagram = "c1-context"'))
            self.tree.write("content/use/guide.md", narrative(body=PROSE + "## The guide {#the-guide}\n\nText.\n"))
            for page_ref in ("architecture/containers/sauron-cli.md", "use/guide.md#the-guide", "requirements/functional.md#req-f-001", "requirements/functional.md#REQ-F-001.2"):
                self.tree.replace(VIEW, 'details = "Go, one binary."', f'details = "Go, one binary."\npage = "{page_ref}"')
                self.assertEqual(self.run_rules(["R1"]), [], page_ref)
                self.tree.replace(VIEW, f'\npage = "{page_ref}"', "")
        with self.subTest("a page that defines elements needs them"):
            self.setUp()
            self.tree.write(f"{CLI_WORKFLOWS}/running-a-book.md", record("view", 'view = "c3"\ndiagram = "c1-context"'))
            self.assertFires("R1", f"{CLI_WORKFLOWS}/running-a-book.md", "defines its elements")
        with self.subTest("two pages claim one alias"):
            self.setUp()
            self.tree.replace(FEATURE, "weight = 1", 'weight = 1\naliases = ["requirements/functional/req-f-001/"]')
            self.assertFires("R1", FUNCTIONAL, f"alias requirements/functional/req-f-001/ is also claimed by {FEATURE}")
        with self.subTest("a section _index.md needs no [extra]"):
            self.setUp()
            self.assertEqual(self.run_rules(["R1"]), [])

    def test_r2(self):
        def swap(file, old, new):
            return lambda t: t.replace(file, old, new)

        cases = [
            ("duplicate", swap(THREATS, 'id = "THR-002"', 'id = "THR-001"'), THREATS, "THR-001 is already defined"),
            ("no scheme", swap(FUNCTIONAL, 'id = "REQ-F-001"', 'id = "REQ-001"'), FUNCTIONAL, "REQ-001 matches no ID scheme"),
            ("the DEC scheme is gone", swap(SYSTEM_DECISIONS, 'id = "ADR-0001"', 'id = "DEC-001"'), SYSTEM_DECISIONS, "DEC-001 matches no ID scheme"),
            ("wrong digits", swap(FEATURE, 'id = "FEAT-01"', 'id = "FEAT-001"'), FEATURE, "needs a 2-digit number"),
            ("a feature in another feature's file", swap(FEATURE, 'id = "FEAT-01"', 'id = "FEAT-02"'), FEATURE, "FEAT-02 must be defined in content/features/feat-02.md"),
            ("wrong kind", swap(FEATURE, 'id = "FEAT-01"', 'id = "ADR-0003"'), FEATURE, "belongs to a adr page"),
            ("a requirement on the threats page", swap(THREATS, 'id = "THR-002"', 'id = "REQ-F-002"'), THREATS, "REQ-F-002 must be defined in content/requirements/functional.md"),
            ("a threat on the controls page", swap(CONTROLS, 'id = "CTL-001"', 'id = "THR-003"'), CONTROLS, "THR-003 must be defined in content/security/threats.md"),
            ("a control on the threats page", swap(THREATS, 'id = "THR-002"', 'id = "CTL-002"'), THREATS, "CTL-002 must be defined in content/security/controls.md"),
            ("bad non-functional scheme", swap(QUALITY_ATTRIBUTES, 'id = "NFR-SEC-001"', 'id = "NFR-XXX-001"'), QUALITY_ATTRIBUTES, "NFR-XXX-001 matches no ID scheme"),
            ("the usability scheme is gone", swap(QUALITY_ATTRIBUTES, 'id = "NFR-SEC-001"', 'id = "NFR-USE-001"'), QUALITY_ATTRIBUTES, "NFR-USE-001 matches no ID scheme"),
            ("a constraint among the quality attributes", swap(QUALITY_ATTRIBUTES, 'id = "NFR-SEC-001"', 'id = "NFR-SUP-001"'), QUALITY_ATTRIBUTES, "NFR-SUP-001 must be defined in content/requirements/constraints.md"),
            ("a quality attribute among the constraints", swap(CONSTRAINTS, 'id = "NFR-PRT-001"', 'id = "NFR-OBS-001"'), CONSTRAINTS, "NFR-OBS-001 must be defined in content/requirements/quality-attributes.md"),
            ("an adr outside decisions/ and the containers", lambda t: t.move(SYSTEM_DECISIONS, "content/other/system.md"), "content/other/system.md", "ADR-0001 must be defined in a page of content/decisions/"),
            ("an adr on a container page that is not design-decisions", lambda t: t.move(DESIGN_DECISIONS, f"{CLI_WORKFLOWS}/notes.md"), f"{CLI_WORKFLOWS}/notes.md", "ADR-0002 must be defined in a page of content/decisions/"),
            ("an adr of a container that names none of its components", swap(DESIGN_DECISIONS, 'elements = ["cmp.run.pipeline"]', 'elements = ["ctx.sauron"]'), DESIGN_DECISIONS, "record ADR-0002: elements name no component of the container sauron-cli"),
            ("an adr of a container that names another container's component", swap(DESIGN_DECISIONS, 'elements = ["cmp.run.pipeline"]', 'elements = ["ctx.sauron", "cmp.sdk.x"]'), DESIGN_DECISIONS, "elements name no component of the container sauron-cli"),
            ("an adr defined on both pages", lambda t: t.write(SYSTEM_DECISIONS, adr_page("ADR-0001", "ADR-0002")), SYSTEM_DECISIONS, "ADR-0002 is already defined"),
            ("element with a hyphen", swap(VIEW, "ctx.operator", "ctx.my-operator"), VIEW, "matches no ID scheme"),
            ("element on the wrong page", swap(VIEW, 'id = "ctx.operator"', 'id = "ctr.operator"'), VIEW, "ctr.operator must be defined in content/architecture/containers/overview.md"),
            ("a run component on its workflow page", swap(VIEW, 'id = "ctx.operator"', 'id = "cmp.run.other"'), VIEW, f"cmp.run.other must be defined in content/{CLI_WORKFLOWS.removeprefix('content/')}/running-a-book.md"),
            ("a step component on its workflow page", swap(VIEW, 'id = "ctx.operator"', 'id = "cmp.int.executor"'), VIEW, "cmp.int.executor must be defined in content/architecture/containers/sauron-cli/executing-a-step.md"),
            ("a host component on its workflow page", swap(VIEW, 'id = "ctx.operator"', 'id = "cmp.host.registry"'), VIEW, "cmp.host.registry must be defined in content/architecture/containers/sauron-cli/hosting-plugins.md"),
            ("an SDK component on its workflow page", swap(VIEW, 'id = "ctx.operator"', 'id = "cmp.sdk.extension"'), VIEW, "cmp.sdk.extension must be defined in content/architecture/containers/sauron-plugin/serving-a-plugin-call.md"),
            ("a criterion defined twice", swap(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "REQ-F-001.1"'), FUNCTIONAL, "REQ-F-001.1 is already defined"),
            ("a criterion of a requirement on another page", swap(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "NFR-SEC-001.2"'), FUNCTIONAL, "NFR-SEC-001.2 must be defined in content/requirements/quality-attributes.md"),
            ("a criterion with a one-digit requirement number", swap(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "REQ-F-1.2"'), FUNCTIONAL, "REQ-F-1.2 needs a 3-digit number"),
            ("a criterion in no scheme", swap(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "AC-001.2"'), FUNCTIONAL, "AC-001.2 matches no ID scheme"),
            ("a criterion without a number", swap(FUNCTIONAL, 'id = "REQ-F-001.2"', 'id = "REQ-F-001."'), FUNCTIONAL, "REQ-F-001. matches no ID scheme"),
            ("a test case ID", swap("content/story.md", 'kind = "narrative"', 'kind = "narrative"\nid = "ITC-001"'), "content/story.md", "ITC-001 matches no ID scheme"),
            # a record page's sections are its records
            ("a record without a heading id", swap(FUNCTIONAL, "## A record {#req-f-001}", "## A record"), FUNCTIONAL, "the heading '## A record' has no {#id}"),
            ("a heading with another record's id", swap(FUNCTIONAL, "{#req-f-001}", "{#req-f-002}"), FUNCTIONAL, "the heading '## A record' is {#req-f-002} where record REQ-F-001 is due ({#req-f-001})"),
            ("a heading with the id in upper case", swap(FUNCTIONAL, "{#req-f-001}", "{#REQ-F-001}"), FUNCTIONAL, "is {#REQ-F-001} where record REQ-F-001 is due"),
            ("a heading after the last record", lambda t: t.replace(FUNCTIONAL, "Why it is a requirement", "Why it is a requirement.\n\n## More {#more}\n\nWords.\n\nWhy it is a requirement"), FUNCTIONAL, "the heading '## More' is no record: nothing follows the last record"),
            ("a record without a section", lambda t: t.replace(THREATS, record_section("THR-002"), ""), THREATS, "record THR-002 has no '## <title> {#thr-002}' section"),
            ("records out of ID order", lambda t: t.write(THREATS, threat_page("THR-002", "THR-001")), THREATS, "records are in ID order: THR-001 comes after THR-002"),
            ("quality attributes out of order", lambda t: t.write(QUALITY_ATTRIBUTES, record("requirement", requirement_record("NFR-SEC-001", "a", 1) + requirement_record("NFR-OBS-001", "b", 1), body=PROSE + record_section("NFR-SEC-001") + record_section("NFR-OBS-001"))), QUALITY_ATTRIBUTES, "records are in ID order: NFR-OBS-001 comes after NFR-SEC-001"),
            ("a lead that is a list", swap(FUNCTIONAL, RECORD_LEAD, "- one item, then another, then a third"), FUNCTIONAL, "the first block under '## A record' must be a paragraph of 20 to 240 characters"),
            ("a lead that is a block component", swap(FUNCTIONAL, RECORD_LEAD, '{% <callout kind="note"> %}\nA note long enough to be a lead.\n{% </callout> %}'), FUNCTIONAL, "must be a paragraph of 20 to 240 characters"),
            ("a lead that is too short", swap(FUNCTIONAL, RECORD_LEAD, "Too short."), FUNCTIONAL, "must be a paragraph of 20 to 240 characters"),
            ("a lead that is too long", swap(FUNCTIONAL, RECORD_LEAD, "word " * 60), FUNCTIONAL, "must be a paragraph of 20 to 240 characters"),
            ("a section that starts with a subheading", swap(SYSTEM_DECISIONS, f"{RECORD_LEAD}\n\n### Context", "### Context"), SYSTEM_DECISIONS, "must be a paragraph of 20 to 240 characters"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R2", file, fragment)
        with self.subTest("an adr on a page of decisions/ other than system.md"):
            self.setUp()
            self.tree.move(SYSTEM_DECISIONS, "content/decisions/other.md")
            self.assertEqual(self.run_rules(["R2"]), [])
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
            ("REQ-F-001", "requirements/functional.md"),
            *((f"NFR-{q}-001", "requirements/quality-attributes.md") for q in ("SEC", "OBS", "REL", "PRF", "MNT")),
            *((f"NFR-{q}-001", "requirements/constraints.md") for q in ("PRT", "SUP")),
            ("THR-001", "security/threats.md"),
            ("CTL-001", "security/controls.md"),
            ("FEAT-03", "features/feat-03.md"),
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
                for path in ("decisions/system.md", "architecture/containers/sauron-cli/design-decisions.md", "architecture/containers/sauron-plugin/design-decisions.md"):
                    self.assertTrue(home.where.fullmatch(path), path)
                for path in ("decisions/adr-0001/x.md", "architecture/containers/sauron-cli.md", "security/threats.md"):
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
            ("supersedes", SYSTEM_DECISIONS, 'dated_by = "commit"', 'dated_by = "commit"\nsupersedes = ["ADR-0042"]', "ADR-0001 supersedes: ADR-0042 is not defined"),
            ("supersedes across the two pages", DESIGN_DECISIONS, 'dated_by = "commit"', 'dated_by = "commit"\nsupersedes = ["ADR-0042"]', "ADR-0002 supersedes: ADR-0042 is not defined"),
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
        with self.subTest("an adr supersedes an adr of the other page"):
            self.setUp()
            self.tree.replace(DESIGN_DECISIONS, 'dated_by = "commit"', 'dated_by = "commit"\nsupersedes = ["ADR-0001"]')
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
            ("dated_by", SYSTEM_DECISIONS, 'dated_by = "commit"', 'ADR-0001: dated_by must be "commit" or "writing"', 'dated_by = "guess"'),
            ("superseded but not named", SYSTEM_DECISIONS, 'status = "accepted"', "ADR-0001 is superseded but no ADR names it", 'status = "superseded"'),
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
        with self.subTest("superseded by an adr of the other page"):
            self.setUp()
            self.tree.replace(SYSTEM_DECISIONS, 'status = "accepted"', 'status = "superseded"')
            self.tree.replace(DESIGN_DECISIONS, 'dated_by = "commit"', 'dated_by = "commit"\nsupersedes = ["ADR-0001"]')
            self.assertEqual(self.run_rules(["R5"]), [])
        with self.subTest("superseded by an adr of its own page"):
            self.setUp()
            self.tree.write(SYSTEM_DECISIONS, adr_page("ADR-0001", "ADR-0003"))
            self.tree.replace(SYSTEM_DECISIONS, 'id = "ADR-0003"\nstatus = "accepted"', 'id = "ADR-0003"\nsupersedes = ["ADR-0001"]\nstatus = "accepted"')
            self.tree.replace(SYSTEM_DECISIONS, 'id = "ADR-0001"\nstatus = "accepted"', 'id = "ADR-0001"\nstatus = "superseded"')
            self.assertEqual(self.run_rules(["R5"]), [])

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
            self.tree.remove(f"{CLI_WORKFLOWS}/running-a-book.md")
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
            ("gap not on known-gaps", lambda t: t.replace("content/security/known-gaps.md", "THR-002", "nothing"), THREATS, "THR-002 is an accepted-gap that content/security/known-gaps.md does not reference"),
            ("gap without known-gaps", lambda t: t.remove("content/security/known-gaps.md"), THREATS, "known-gaps.md does not reference"),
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
            self.tree.remove("content/security/known-gaps.md")
            self.assertEqual(self.run_rules(["R7"]), [])

    def test_r8(self):
        story = "content/story.md"
        cases = [
            ("no lead", lambda t: t.replace(story, LEAD, 'description = "  "'), story, "no lead"),
            ("no audience", lambda t: t.replace(story, 'audience = ["developer"]', "audience = []"), story, "no audience"),
            ("no level", lambda t: t.replace(story, 'level = "detail"', ""), story, "no level"),
            ("no takeaways on a narrative", lambda t: t.replace(story, "{% <takeaways> %}", "{% <callout kind=\"note\"> %}"), story, "no takeaways block"),
            ("no takeaways on a feature", lambda t: t.replace(FEATURE, "{% <takeaways> %}", "{% <callout kind=\"note\"> %}"), FEATURE, "no takeaways block"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R8", file, fragment)
        with self.subTest("a view needs no takeaways, whatever its level"):
            self.setUp()
            self.assertEqual(self.run_rules(["R8"]), [])
            self.tree.replace(VIEW, 'level = "detail"', 'level = "overview"')
            self.assertEqual(self.run_rules(["R8"]), [])
        with self.subTest("a record page needs no takeaways"):
            self.setUp()
            self.assertEqual(self.run_rules(["R8"]), [])
        with self.subTest("a reference page needs no takeaways"):
            self.setUp()
            self.tree.replace(story, 'level = "detail"', 'level = "reference"')
            self.tree.replace(story, TAKEAWAYS, "")
            self.assertEqual(self.run_rules(["R8"]), [])
        with self.subTest("a section _index.md has no lead, audience or level"):
            self.setUp()
            self.assertEqual(self.run_rules(["R8"]), [])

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
        story = "content/story.md"
        cases = [
            ("body link to a missing file", lambda t: t.replace(VIEW, link + "README.md#some-heading", link + "gone.md"), VIEW, "gone.md does not exist"),
            ("body link with a bad anchor", lambda t: t.replace(VIEW, "#some-heading)", "#nowhere)"), VIEW, "no heading with the anchor #nowhere"),
            ("rules", lambda t: t.replace(SYSTEM_DECISIONS, "README.md#some-heading", "README.md#missing"), SYSTEM_DECISIONS, "#missing"),
            ("rules of a record on the other page", lambda t: t.replace(DESIGN_DECISIONS, "README.md#some-heading", "README.md#missing"), DESIGN_DECISIONS, "#missing"),
            ("a rule that is a missing file", lambda t: t.replace(SYSTEM_DECISIONS, 'rules = ["README.md#some-heading"]', 'rules = ["cli/x.go"]'), SYSTEM_DECISIONS, "cli/x.go does not exist"),
            ("source", lambda t: t.replace(VIEW, 'source = "README.md#some-heading"', 'source = "nope/"'), VIEW, "nope/ does not exist"),
            ("absolute path", lambda t: t.replace(VIEW, 'source = "README.md#some-heading"', 'source = "/README.md"'), VIEW, "must be a path relative to the repository root"),
            ("repository URL in another case", lambda t: t.replace(VIEW, link + "README.md#some-heading", "https://github.com/delfimarime/sauron/blob/main/nope.go"), VIEW, "nope.go does not exist"),
            ("relative link out of the site", lambda t: t.replace(story, "- one point", "- one point [x](../../cli/NOPE.md)"), story, "relative link ../../cli/NOPE.md"),
            ("relative link to a page", lambda t: t.replace(story, "- one point", "- one point [x](../next/)"), story, "relative link ../next/"),
            ("relative link to the generated vocabulary pages", lambda t: t.replace(story, "- one point", "- one point [x](../vocabulary/gitlab-ci/)"), story, "relative link ../vocabulary/gitlab-ci/"),
            ("root-relative link", lambda t: t.replace(story, "- one point", "- one point [x](/cli/README.md)"), story, "relative link /cli/README.md"),
            ("product_version differs", lambda t: t.replace("../cli/package.json", '"0.0.1"', '"0.1.0"'), "config.toml", "product_version 0.0.1 is not cli/package.json's version 0.1.0"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R10", file, fragment)
        with self.subTest("a directory and an anchor on a non-Markdown file pass"):
            self.setUp()
            (self.repo / "cli").mkdir(exist_ok=True)
            (self.repo / "cli" / "x.go").write_text("package x\n", encoding="utf-8")
            self.tree.replace(SYSTEM_DECISIONS, 'rules = ["README.md#some-heading"]', 'rules = ["cli", "cli/x.go#anchor"]')
            self.assertEqual(self.run_rules(["R10"]), [])
        with self.subTest("a link to a file of static/ passes"):
            self.setUp()
            self.assertEqual(self.run_rules(["R10"]), [])

    def test_r11(self):
        story = "content/story.md"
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
            ("a callout of kind inferred", '{% <callout kind="inferred"> %}\nGuess.\n{% </callout> %}'),
            ("the old wording", "The requirements are reverse-engineered."),
            ("the old wording, capitalised", "Reverse-Engineered from the code."),
            ("the old chip", "A page that is not yet reviewed."),
        ):
            with self.subTest(name):
                self.setUp()
                self.tree.replace(story, "- one point", f"- one point\n\n{text}")
                self.assertFires("R11", story, "a release page never says")
        with self.subTest("a callout of another kind"):
            self.setUp()
            self.tree.replace(story, "- one point", '- one point\n\n{% <callout kind="note"> %}\nA note.\n{% </callout> %}')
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
        story = "content/story.md"
        cases = [
            ("a source line in the body", lambda t: t.replace(story, "- one point", "- one point, see cli/run.go:42 for it"), story, "run.go:42' refers to a line of source"),
            ("a line anchor", lambda t: t.replace(story, "- one point", "- one point, see cli/run.go#L10 for it"), story, "run.go#L10'"),
            ("a line anchor in a link", lambda t: t.replace(story, "- one point", f"- [x]({REPO}cli/run.go#L10-L12)"), story, "run.go#L10'"),
            ("a source line in inline code", lambda t: t.replace(story, "- one point", "- one point, see `cli/run.go:42` for it"), story, "run.go:42'"),
            ("a source line in the title", lambda t: t.replace(story, 'title = "A title"', 'title = "Why run.go:7"'), story, "run.go:7'"),
            ("a source line in the lead", lambda t: t.replace(story, LEAD, 'description = "The lead points at check.py:12 for the rule."'), story, "check.py:12'"),
            ("a source line in a record's rules", lambda t: t.replace(SYSTEM_DECISIONS, 'rules = ["README.md#some-heading"]', 'rules = ["README.md#some-heading", "go.mod:3"]'), SYSTEM_DECISIONS, "go.mod:3'"),
            ("a source line in a criterion", lambda t: t.replace(FUNCTIONAL, 'then = "it exits zero"', 'then = "it exits as run.go:3 does"'), FUNCTIONAL, "run.go:3'"),
            ("a source line in an element", lambda t: t.replace(VIEW, 'role = "Tests"', 'role = "Tests, see x.yaml:9"'), VIEW, "x.yaml:9'"),
            ("a fenced go block", lambda t: t.replace(story, "- one point", "- one point\n\n```go\nfmt.Println()\n```\n"), story, "a fenced go block is only allowed under content/extend/"),
            ("a fenced proto block", lambda t: t.replace(story, "- one point", "- one point\n\n```proto highlight\nmessage A {}\n```\n"), story, "a fenced proto block"),
            ("a fenced Go block, upper case", lambda t: t.replace(story, "- one point", "- one point\n\n~~~Go\nfmt.Println()\n~~~\n"), story, "a fenced go block"),
            ("a fenced go block with Zola's comma annotations", lambda t: t.replace(story, "- one point", "- one point\n\n```go,linenos\nfmt.Println()\n```\n"), story, "a fenced go block"),
            ("a fenced go block with hl_lines", lambda t: t.replace(story, "- one point", "- one point\n\n```go,hl_lines=2\nfmt.Println()\n```\n"), story, "a fenced go block"),
            ("a fenced golang block", lambda t: t.replace(story, "- one point", "- one point\n\n```golang\nfmt.Println()\n```\n"), story, "a fenced go block"),
            ("a fenced protobuf block", lambda t: t.replace(story, "- one point", "- one point\n\n```protobuf\nmessage A {}\n```\n"), story, "a fenced proto block"),
            ("a line anchor on a Makefile", lambda t: t.replace(story, "- one point", "- See https://github.com/Delfimarime/sauron/blob/main/cli/Makefile#L12 here."), story, "Makefile#L12'"),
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
        with self.subTest("a fenced go and proto block under content/extend/"):
            self.setUp()
            self.tree.write("content/extend/_index.md", section("Extend", "extend/building-a-plugin/"))
            self.tree.write("content/extend/building-a-plugin.md", narrative(body=PROSE + "```go\nfmt.Println()\n```\n```proto\nmessage A {}\n```\n"))
            self.assertEqual(self.run_rules(["R12"]), [])
        with self.subTest("a source line is still refused under content/extend/"):
            self.setUp()
            self.tree.write("content/extend/building-a-plugin.md", narrative(body=PROSE + "See run.go:3.\n"))
            self.assertFires("R12", "content/extend/building-a-plugin.md", "run.go:3'")

    def test_r13(self):
        index = "content/use/_index.md"
        cases = [
            ("a description", lambda t: t.replace(index, "weight = 1", "weight = 1\n" + LEAD), "'description' is not allowed in a section _index.md"),
            ("an [extra] table", lambda t: t.write(index, section("Use", "use/commands/").rstrip("\n").removesuffix("+++") + '[extra]\nkind = "narrative"\n+++\n'), "'extra' is not allowed in a section _index.md"),
            ("aliases", lambda t: t.replace(index, "weight = 1", 'weight = 1\naliases = ["x/"]'), "'aliases' is not allowed in a section _index.md"),
            ("a template", lambda t: t.replace(index, "weight = 1", 'weight = 1\ntemplate = "section.html"'), "'template' is not allowed in a section _index.md"),
            ("a draft flag", lambda t: t.replace(index, "weight = 1", "weight = 1\ndraft = true"), "'draft' is not allowed in a section _index.md"),
            ("a body", lambda t: t.write(index, section("Use", "use/commands/") + "Some text.\n"), "a section _index.md must have no body"),
            ("render true", lambda t: t.replace(index, "render = false", "render = true"), "render must be false"),
            ("render a string", lambda t: t.replace(index, "render = false", 'render = "false"'), "render must be false"),
            ("no render", lambda t: t.replace(index, "render = false\n", ""), "'render' is missing"),
            ("no redirect_to", lambda t: t.replace(index, 'redirect_to = "use/commands/"\n', ""), "'redirect_to' is missing"),
            ("an empty redirect_to", lambda t: t.replace(index, 'redirect_to = "use/commands/"', 'redirect_to = ""'), "redirect_to must name the section's first page"),
            ("no sort_by", lambda t: t.replace(index, 'sort_by = "weight"\n', ""), "'sort_by' is missing"),
            ("a sort_by other than weight", lambda t: t.replace(index, 'sort_by = "weight"', 'sort_by = "title"'), 'sort_by must be "weight"'),
            ("no weight", lambda t: t.replace(index, "weight = 1\n", ""), "'weight' is missing"),
        ]
        for name, mutate, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R13", index, fragment)
        with self.subTest("a section beside a page of the same URL is an ordinary section"):
            self.setUp()
            containers = "content/architecture/containers"
            self.tree.write(f"{containers}/sauron-cli.md", record("view", 'view = "c2"\ndiagram = "c1-context"'))
            self.tree.write(f"{containers}/sauron-cli/_index.md", section("Sauron CLI", "architecture/containers/sauron-cli/"))
            self.assertEqual(self.run_rules(["R1", "R13"]), [])
            self.tree.replace(f"{containers}/sauron-cli/_index.md", "render = false", "render = true")
            self.assertFires("R13", f"{containers}/sauron-cli/_index.md", "render must be false")
        with self.subTest("the root _index.md is not a section"):
            self.setUp()
            self.assertEqual(self.run_rules(["R13"]), [])
        with self.subTest("a section fault is reported by R13 only, once"):
            self.setUp()
            self.tree.replace(index, "render = false", 'render = "false"')
            self.tree.replace(index, 'redirect_to = "use/commands/"', 'redirect_to = ""')
            self.tree.replace(index, 'sort_by = "weight"', 'sort_by = "title"\ntemplate = ""\ncolour = "red"')
            self.assertEqual(self.run_rules(["R1"]), [])
            self.assertEqual(len(self.run_rules(["R13"])), 5)
        with self.subTest("a whitespace-only body is no body"):
            self.setUp()
            self.tree.write(index, section("Use", "use/commands/") + "\n  \n")
            self.assertEqual(self.run_rules(["R13"]), [])

    def test_r14(self):
        story = "content/story.md"
        use = "content/use/commands.md"
        short = "Only a few words here.\n"
        with self.subTest("a short body"):
            self.setUp()
            self.tree.replace(story, PROSE, short)
            self.assertFires("R14", story, "the body has")
        with self.subTest("an empty body"):
            self.setUp()
            self.tree.write(use, narrative(body=""))
            self.assertFires("R14", use, "the body has 0 words")
        with self.subTest("headings and component tags do not count"):
            self.setUp()
            padding = "# " + "word " * 30 + '\n{{ <ref id="ADR-0001" /> }}\n{% <callout kind="note" extra="' + "word " * 30 + '"> %}\n{% </callout> %}\n'
            self.tree.write(use, narrative(body=short + padding))
            self.assertFires("R14", use, "the body has 5 words")
        with self.subTest("an HTML comment does not count"):
            self.setUp()
            self.tree.write(use, narrative(body="## Heading\n\n<!-- " + "word " * 25 + "-->\n<!--\n" + "word " * 25 + "\n-->\n" + short))
            self.assertFires("R14", use, "the body has 5 words")
        with self.subTest("a bullet inside a block component counts"):
            self.setUp()
            self.tree.write(use, narrative(body=f"{short}{TAKEAWAYS}"))
            self.assertFires("R14", use, "the body has 7 words")
        with self.subTest("a draft is exempt"):
            self.setUp()
            self.tree.write(use, page('kind = "narrative"\naudience = ["developer"]\nlevel = "reference"', top="draft = true", body=""))
            self.assertEqual(self.run_rules(["R14"]), [])
        with self.subTest("a page that says draft = false is not exempt"):
            self.setUp()
            self.tree.write(use, page('kind = "narrative"\naudience = ["developer"]\nlevel = "reference"', top="draft = false", body=short))
            self.assertFires("R14", use, "the body has")
        with self.subTest("twenty words pass"):
            self.setUp()
            self.tree.write(use, narrative(body=" ".join(["word"] * 20) + "\n"))
            self.assertEqual(self.run_rules(["R14"]), [])
        with self.subTest("nineteen words fail"):
            self.setUp()
            self.tree.write(use, narrative(body=" ".join(["word"] * 19) + "\n"))
            self.assertFires("R14", use, "the body has 19 words")
        with self.subTest("the root page is counted"):
            self.setUp()
            self.tree.replace("content/_index.md", PROSE, "")
            self.assertFires("R14", "content/_index.md", "the body has 0 words")
        with self.subTest("a section _index.md is not counted"):
            self.setUp()
            self.assertEqual(self.run_rules(["R14"]), [])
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
        story = "content/story.md"
        cases = [
            ("a link to a Go file", lambda t: t.replace(VIEW, "See [the readme]", f"See [x]({REPO}cli/internal/run.go) and [the readme]"), VIEW, "cli/internal/run.go points at code"),
            ("a link to a Go file, with an anchor", lambda t: t.replace(VIEW, "See [the readme]", f"See [x]({REPO}cli/run.go#symbol) and [the readme]"), VIEW, "cli/run.go#symbol points at code"),
            ("a link to a test file", lambda t: t.replace(VIEW, "See [the readme]", f"See [x]({REPO}cli/run_test.go) and [the readme]"), VIEW, "cli/run_test.go points at code"),
            ("a link to a package directory", lambda t: t.replace(VIEW, "See [the readme]", "See [x](https://github.com/Delfimarime/sauron/tree/main/cli/internal) and [the readme]"), VIEW, "cli/internal points at code"),
            ("a link to a fixture", lambda t: t.replace(VIEW, "See [the readme]", f"See [x]({REPO}integration-test/testdata/a.feature) and [the readme]"), VIEW, "a.feature points at code"),
            ("a rule that is a Go file", lambda t: t.replace(SYSTEM_DECISIONS, 'rules = ["README.md#some-heading"]', 'rules = ["cli/x.go"]'), SYSTEM_DECISIONS, "cli/x.go points at code"),
            ("an element source that is a directory", lambda t: t.replace(VIEW, 'source = "README.md#some-heading"', 'source = "cli/internal/"'), VIEW, "cli/internal/ points at code"),
            ("a Go file named in the body", lambda t: t.replace(story, "- one point", "- see secret_mask.go for it"), story, "'secret_mask.go' names code"),
            ("a Go file named in inline code", lambda t: t.replace(story, "- one point", "- see `secret_mask.go` for it"), story, "'secret_mask.go' names code"),
            ("a test function named in the body", lambda t: t.replace(story, "- one point", "- TestSecretMask checks it"), story, "'TestSecretMask' names code"),
            ("a Go file named in the title", lambda t: t.replace(story, 'title = "A title"', 'title = "About run.go"'), story, "'run.go' names code"),
            ("a Go file named in the lead", lambda t: t.replace(story, LEAD, 'description = "The lead says registry.go is where it sits."'), story, "'registry.go' names code"),
            ("a Go file named in a criterion's when", lambda t: t.replace(FUNCTIONAL, 'when = "`sauron run` ends"', 'when = "main.go runs"'), FUNCTIONAL, "'main.go' names code"),
            ("a test function named in a criterion's then", lambda t: t.replace(FUNCTIONAL, 'then = "it exits zero"', 'then = "TestRun passes"'), FUNCTIONAL, "'TestRun' names code"),
            ("a Go file named in an element's details", lambda t: t.replace(VIEW, 'details = "Go, one binary."', 'details = "Built in main.go."'), VIEW, "'main.go' names code"),
            # V3: a repository link only on a developer surface
            ("a repository link on a user page", lambda t: t.replace(story, "- one point", f"- [x]({REPO}README.md#some-heading)"), story, "README.md#some-heading is a repository link outside a developer surface"),
            ("a repository link on a requirement page", lambda t: t.replace(FUNCTIONAL, "Why it is a requirement", f"[x]({REPO}cli/CONSTITUTION.md) is why it is a requirement"), FUNCTIONAL, "cli/CONSTITUTION.md is a repository link outside a developer surface"),
            ("a repository link on a feature", lambda t: t.replace(FEATURE, "See ", f"See [x]({REPO}README.md) and "), FEATURE, "README.md is a repository link outside a developer surface"),
            ("a repository link that is no file", lambda t: t.replace(story, "- one point", "- [x](https://github.com/Delfimarime/sauron/issues)"), story, "issues is a repository link outside a developer surface"),
            ("a repository link in a deep block that is not for engineers", lambda t: t.replace(story, "- one point", f'- one\n\n{{% <deep title="Source"> %}}\n[x]({REPO}README.md)\n{{% </deep> %}}\n'), story, "README.md is a repository link outside a developer surface"),
            ("a repository link after a for-engineers block", lambda t: t.replace(story, "- one point", f'- one\n\n{{% <deep title="For engineers: x"> %}}\nText.\n{{% </deep> %}}\n\n[x]({REPO}README.md)\n'), story, "README.md is a repository link outside a developer surface"),
            ("an advisory form on another page", lambda t: t.replace(story, "- one point", "- [x](https://github.com/Delfimarime/sauron/security/advisories/new)"), story, "security/advisories/new is a repository link outside a developer surface"),
            ("a source on a user page", lambda t: t.write("content/use/internals.md", record("view", 'view = "c1"\ndiagram = "c1-context"\n[[extra.elements]]\nid = "ctx.x"\nname = "X"\ntype = "System"\nrole = "x"\nsource = "README.md"\n')), "content/use/internals.md", "README.md is a repository path outside a developer surface"),
            ("a rule on a user page", lambda t: t.write("content/use/decisions.md", adr_page("ADR-0007", top="aliases = []")), "content/use/decisions.md", "README.md#some-heading is a repository path outside a developer surface"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R15", file, fragment)
        passes = [
            ("a package and a type named", "- the `plugin` package and its Registry type, not a file"),
            ("a word that merely looks like one", "- the Test plan, a Tester, a go command and a .go suffix"),
            ("a Go file in a fenced block", "- one point\n\n```text\nsecret_mask.go TestSecretMask\n```\n"),
            ("a link to a for-engineers block", f'- one\n\n{{% <deep title="For engineers: where it sits"> %}}\n[x]({REPO}cli/CONSTITUTION.md#a), [y]({REPO}plugin-sdk/extension.proto)\n{{% </deep> %}}\n'),
            ("the address of the site, which is no repository", "- [x](https://example.github.io/sauron/use/)"),
        ]
        for name, text in passes:
            with self.subTest(name):
                self.setUp()
                self.tree.replace(story, "- one point", text)
                self.assertEqual(self.run_rules(["R15"]), [])
        with self.subTest("a rule that is a README passes"):
            self.setUp()
            self.assertEqual(self.run_rules(["R15"]), [])
        for name, file in (
            ("Contributing", "content/project/contributing.md"),
            ("CI pipeline", "content/project/ci-pipeline.md"),
            ("a page of architecture/", "content/architecture/containers/overview.md"),
            ("a page of decisions/", "content/decisions/other.md"),
        ):
            with self.subTest(f"a repository link passes on {name}"):
                self.setUp()
                self.tree.write(file, narrative(body=PROSE + f"[x]({REPO}cli/CONSTITUTION.md#a) and [y]({REPO}plugin-sdk/extension.proto).\n"))
                self.assertEqual(self.run_rules(["R15"]), [])
            with self.subTest(f"a link to a Go file is still refused on {name}"):
                self.setUp()
                self.tree.write(file, narrative(body=PROSE + f"[x]({REPO}cli/run.go)\n"))
                self.assertFires("R15", file, "cli/run.go points at code")
        with self.subTest("Reporting's advisory form passes"):
            self.setUp()
            self.tree.write("content/security/reporting.md", narrative(body=PROSE + "[the form](https://github.com/Delfimarime/sauron/security/advisories/new)\n"))
            self.assertEqual(self.run_rules(["R15"]), [])
        with self.subTest("another repository link on Reporting is refused"):
            self.setUp()
            self.tree.write("content/security/reporting.md", narrative(body=PROSE + f"[the form](https://github.com/Delfimarime/sauron/security/advisories/new) and [x]({REPO}README.md)\n"))
            self.assertFires("R15", "content/security/reporting.md", "README.md is a repository link outside a developer surface")
        with self.subTest("a Go file is named under content/extend/"):
            self.setUp()
            self.tree.write("content/extend/_index.md", section("Extend", "extend/building-a-plugin/"))
            self.tree.write("content/extend/building-a-plugin.md", narrative(body=PROSE + "Write main.go and run TestMain.\n```go\nfmt.Println()\n```\n"))
            self.assertEqual(self.run_rules(["R15"]), [])
        with self.subTest("a link to a Go file is still refused under content/extend/"):
            self.setUp()
            self.tree.write("content/extend/building-a-plugin.md", narrative(body=PROSE + f"[x]({REPO}cli/run.go)\n"))
            self.assertFires("R15", "content/extend/building-a-plugin.md", "cli/run.go points at code")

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
        story = "content/story.md"
        cases = [
            ("a takeaways block on a view", lambda t: t.replace(VIEW, "See [the readme]", TAKEAWAYS + "See [the readme]"), VIEW, "no takeaways block"),
            ("a Legend heading", lambda t: t.replace(VIEW, "See [the readme]", "## Legend\n\nBoxes.\n\nSee [the readme]"), VIEW, "no 'Legend' heading"),
            ("a Relationships heading", lambda t: t.replace(VIEW, "See [the readme]", "### relationships\n\nSee [the readme]"), VIEW, "no 'relationships' heading"),
            ("a Notes heading", lambda t: t.replace(VIEW, "See [the readme]", "## Notes ##\n\nSee [the readme]"), VIEW, "no 'Notes' heading"),
            ("a Zoom heading", lambda t: t.replace(VIEW, "See [the readme]", "## Zoom\n\nSee [the readme]"), VIEW, "no 'Zoom' heading"),
            ("a From | To table", lambda t: t.replace(VIEW, "See [the readme]", "| From | To | Label |\n|---|---|---|\n| a | b | c |\n\nSee [the readme]"), VIEW, "no From | To table"),
            ("a From | To table without outer pipes", lambda t: t.replace(VIEW, "See [the readme]", "From | To\n--- | ---\na | b\n\nSee [the readme]"), VIEW, "no From | To table"),
            ("an element ID in the body", lambda t: t.replace(story, "- one point", "- one point about ctx.sauron"), story, "'ctx.sauron' is an element ID"),
            ("an element ID in the title", lambda t: t.replace(story, 'title = "A title"', 'title = "About cmp.host.registry"'), story, "'cmp.host.registry' is an element ID"),
            ("an element ID in the lead", lambda t: t.replace(story, LEAD, 'description = "The lead says ctr.cli is where it runs."'), story, "'ctr.cli' is an element ID"),
            ("an element ID in the body of a view", lambda t: t.replace(VIEW, "See [the readme]", "Also ctx.operator.\n\nSee [the readme]"), VIEW, "'ctx.operator' is an element ID"),
            ("an element ID in the body of a record page", lambda t: t.replace(FUNCTIONAL, "Why it is a requirement", "Why ctx.sauron is a requirement"), FUNCTIONAL, "'ctx.sauron' is an element ID"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R17", file, fragment)
        passes = [
            ("an element ID in a ref", story, "- one point {{ <ref id=\"ctx.sauron\" /> }} and {{ <ref id='cmp.host.registry' /> }}"),
            ("a takeaways block on a narrative page", story, "- one point"),
            ("a Notes heading on a narrative page", story, "- one point\n\n## Notes\n\nText.\n"),
            ("a From | To table on a narrative page", story, "- one point\n\n| From | To |\n|---|---|\n| a | b |\n"),
            ("a name that is no element ID", story, "- one point about ctx.Done, ctx_cancel and the ctx package"),
        ]
        for name, file, text in passes:
            with self.subTest(name):
                self.setUp()
                self.tree.replace(file, "- one point", text)
                self.assertEqual(self.run_rules(["R17"]), [])
        with self.subTest("a view's headings and table headers that only look alike pass"):
            self.setUp()
            self.tree.replace(VIEW, "See [the readme]", "## Elements\n\n| Element | Type | Role | Details |\n|---|---|---|---|\n\n## Notation\n\nSee [the readme]")
            self.assertEqual(self.run_rules(["R17"]), [])
        with self.subTest("a Legend heading in a fenced block passes"):
            self.setUp()
            self.tree.replace(VIEW, "See [the readme]", "```text\n## Legend\n```\n\nSee [the readme]")
            self.assertEqual(self.run_rules(["R17"]), [])

    def test_r18(self):
        guide = "content/use/commands.md"
        # a link into the site, in the root README; the file R18 reads is its own
        def link(target):
            return lambda t: t.replace("../README.md", "are on the site.", f"are on the site, see [x]({SITE}{target}).")

        cases = [
            ("a page that does not exist", link("/nowhere/"), "README.md", f"{SITE}/nowhere/ names no page of content/"),
            ("a page that is an old URL, an alias", link("/requirements/functional/req-f-001/"), "README.md", "names no page of content/"),
            ("a section, which renders nothing", link("/requirements/"), "README.md", "names no page of content/"),
            ("a fragment that is no id", link("/requirements/functional/#nowhere"), "README.md", "has no heading id, record, criterion or element ID nowhere"),
            ("a heading that has no explicit id", link("/use/commands/#some-heading"), "README.md", "has no heading id, record, criterion or element ID some-heading"),
            ("a record anchor in upper case", link("/requirements/functional/#REQ-F-001"), "README.md", "ID REQ-F-001"),
            ("a criterion that does not exist", link("/requirements/functional/#REQ-F-001.9"), "README.md", "ID REQ-F-001.9"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R18", file, fragment)
        self.tree.write(guide, narrative(body=PROSE + "## The guide {#the-guide}\n\nText.\n\n<a id=\"anchor\"></a>Text.\n"))
        for name, target in (
            ("the address of the site", ""),
            ("the address with a slash", "/"),
            ("a page", "/story/"),
            ("a page without the trailing slash", "/story"),
            ("a page and no fragment", "/requirements/functional/"),
            ("a page by its slug", "/features/run/"),
            ("an explicit heading id", "/use/commands/#the-guide"),
            ("an inline anchor", "/use/commands/#anchor"),
            ("a record anchor", "/requirements/functional/#req-f-001"),
            ("a criterion anchor", "/requirements/functional/#REQ-F-001.2"),
            ("an element ID", "/architecture/context/#ctx.sauron"),
            ("an adr of the other page", "/architecture/containers/sauron-cli/design-decisions/#adr-0002"),
        ):
            with self.subTest(f"{name} resolves"):
                self.setUp()
                self.tree.write(guide, narrative(body=PROSE + "## The guide {#the-guide}\n\nText.\n\n<a id=\"anchor\"></a>Text.\n"))
                link(target)(self.tree)
                self.assertEqual(self.run_rules(["R18"]), [])
        with self.subTest("a link followed by punctuation resolves"):
            self.setUp()
            self.tree.replace("../README.md", "are on the site.", f"are on the site (see {SITE}/story/, {SITE}/story/#nowhere.")
            self.assertFires("R18", "README.md", "story.md has no heading id, record, criterion or element ID nowhere")
        for name in check.SITE_LINKERS:
            with self.subTest(f"{name} is read"):
                self.setUp()
                self.tree.write(f"../{name}", f"# T\n\n[x]({SITE}/nowhere/)\n")
                self.assertFires("R18", name, "names no page of content/")
        self.assertEqual(len(check.SITE_LINKERS), 11)
        with self.subTest("a file that is not one of the eleven is not read"):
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
            self.tree.write("config.toml", '[extra]\ngithub = "https://github.com/Delfimarime/sauron"\nproduct_version = "0.0.1"\n')
            link("/nowhere/")(self.tree)
            self.assertEqual(self.run_rules(["R18"]), [])
        with self.subTest("a base_url with a slash at its end"):
            self.setUp()
            self.tree.write("config.toml", f'base_url = "{SITE}/"\n[extra]\ngithub = "https://github.com/Delfimarime/sauron"\nproduct_version = "0.0.1"\n')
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
        for block in ("- a list", "1. a list", "| a | b |", "> quoted", "### heading", "```\ncode\n```", "{% <callout> %}", ""):
            with self.subTest(block):
                self.assertEqual(check.lead(block), "")

    def test_heading_ids_find_explicit_ids_and_inline_anchors_outside_fences(self):
        body = '# T {#top}\n## No id\n### Deep {#deep}\n<a id="mark"></a>text\n```\n## Fenced {#fenced}\n```\n'
        self.assertEqual(check.heading_ids(body), {"top", "deep", "mark"})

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
        self.tree.replace("content/story.md", "- one point", "- TODO")
        code, out = self.main()
        self.assertEqual(code, 1)
        self.assertRegex(out, r"^R11 content/story\.md: .*TODO")

    def test_a_violation_of_r18_names_the_file_of_the_repository(self):
        self.tree.write("../cli/README.md", f"[x]({SITE}/nowhere/)\n")
        code, out = self.main("--only", "R18")
        self.assertEqual(code, 1)
        self.assertRegex(out, r"^R18 cli/README\.md: ")

    def test_only_runs_the_named_rules(self):
        self.tree.replace("content/story.md", "- one point", "- TODO")
        self.assertEqual(self.main("--only", "R7,R12")[0], 0)
        self.assertEqual(self.main("--only", "R11")[0], 1)

    def test_only_rejects_an_unknown_rule(self):
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as raised:
            self.main("--only", "R19")
        self.assertEqual(raised.exception.code, 2)

    def test_only_accepts_the_last_rules(self):
        self.assertEqual(self.main("--only", "R12,R13,R14,R15,R16,R17,R18"), (0, ""))

    def test_there_are_eighteen_rules(self):
        self.assertEqual(list(check.RULES), [f"R{i}" for i in range(1, 19)])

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
        self.assertRegex(out, r"^R4 content/requirements/functional\.md: ")


if __name__ == "__main__":
    unittest.main()
