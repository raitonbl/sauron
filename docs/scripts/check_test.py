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


# 28 words: a page needs 20 outside headings and component tags (R14)
PROSE = (
    "This page says what the tool does, for whom and why, in plain sentences that a reader can follow "
    "without opening any other page of the site first.\n"
)


def page(extra: str, top: str = "", taxonomies: str = "", body: str = "", weight: bool = True) -> str:
    return (
        f'+++\ntitle = "A title"\n{LEAD}\n{"weight = 1" if weight else ""}\n{top}\n'
        f"{taxonomies}\n[extra]\n{extra}\n+++\n{body}"
    )


def narrative(level: str = "reference", body: str = PROSE, extra: str = "") -> str:
    return page(f'kind = "narrative"\naudience = ["developer"]\nlevel = "{level}"\n{extra}', body=body)


def record(kind: str, extra: str, taxonomies: str = "", top: str = "", body: str = PROSE) -> str:
    return page(f'kind = "{kind}"\naudience = ["developer"]\nlevel = "detail"\n{extra}', top, taxonomies, body)


def section(title: str, first_page: str) -> str:
    return f'+++\ntitle = "{title}"\nweight = 1\nsort_by = "weight"\nrender = false\nredirect_to = "{first_page}"\n+++\n'


ADR_BODY = "".join(f"## {h}\n\n{PROSE}\n" for h in ("Context", "Decision", "Alternatives considered", "Consequences"))
TAKEAWAYS = "{% <takeaways> %}\n- one point\n{% </takeaways> %}\n"
ELEMENTS = (
    '[[extra.elements]]\nid = "ctx.operator"\nname = "Operator"\ntype = "Person"\nrole = "Runs scenarios"\n'
    '[[extra.elements]]\nid = "ctx.sauron"\nname = "Sauron"\ntype = "System"\nrole = "Tests"\n'
    'details = "Go, one binary."\nsource = "README.md#some-heading"\n'
)
NON_FUNCTIONAL = "content/requirements/non-functional"
QUALITY_ATTRIBUTES = f"{NON_FUNCTIONAL}/quality-attributes"
CONSTRAINTS = f"{NON_FUNCTIONAL}/constraints"
CLI_WORKFLOWS = "content/architecture/containers/sauron-cli"


def criteria(requirement: str, *numbers: int) -> str:
    return "".join(
        f'[[extra.criteria]]\nid = "{requirement}.{n}"\ngiven = "a feature file whose scenario passes"\n'
        'when = "`sauron run` ends"\nthen = "it exits zero"\n'
        for n in numbers
    )


def requirement(rid: str, area: str, *numbers: int) -> str:
    return record("requirement", f'id = "{rid}"\narea = "{area}"\npriority = "unset"\n{criteria(rid, *numbers)}')

ALL_REQUIREMENTS = '["REQ-F-001", "NFR-SEC-001", "NFR-PRT-001"]'

# A tree that passes every rule, including R4 of --complete.
VALID = {
    "config.toml": '[extra]\ngithub = "https://github.com/Delfimarime/sauron"\nproduct_version = "0.0.1"\n',
    "../cli/package.json": '{\n  "name": "sauron",\n  "version": "0.0.1"\n}\n',
    "../README.md": "# Title\n\n## Some heading\n\n```\n# not a heading\n```\n\n## Some heading\n",
    "content/_index.md": '+++\ntitle = "Sauron"\n' + LEAD + '\ntemplate = "landing.html"\n[extra]\nkind = "narrative"\n'
    'audience = ["developer"]\nlevel = "reference"\n+++\n' + PROSE,
    "content/story.md": narrative("detail", PROSE + TAKEAWAYS),
    "content/requirements/_index.md": section("Requirements", "requirements/catalogue/"),
    "content/requirements/catalogue.md": narrative(extra='listing = "requirements"'),
    "content/requirements/functional/_index.md": section("Functional", "requirements/functional/req-f-001/"),
    f"{NON_FUNCTIONAL}/_index.md": section("Non-functional", "requirements/non-functional/quality-attributes/nfr-sec-001/"),
    f"{QUALITY_ATTRIBUTES}/_index.md": section("Quality attributes", "requirements/non-functional/quality-attributes/nfr-sec-001/"),
    f"{CONSTRAINTS}/_index.md": section("Constraints", "requirements/non-functional/constraints/nfr-prt-001/"),
    "content/use/_index.md": section("Use", "use/vocabulary/"),
    "content/use/vocabulary.md": narrative(body=PROSE + "[The page](../../vocabulary/gitlab-ci/), [a view](../../diagrams/c1-context.svg).\n"),
    "static/diagrams/c1-context.svg": "<svg/>\n",
    "content/requirements/functional/req-f-001.md": record(
        "requirement", 'id = "REQ-F-001"\narea = "report"\npriority = "must"\n' + criteria("REQ-F-001", 1, 2)
    ),
    f"{QUALITY_ATTRIBUTES}/nfr-sec-001.md": requirement("NFR-SEC-001", "secrets", 1),
    f"{CONSTRAINTS}/nfr-prt-001.md": requirement("NFR-PRT-001", "platforms", 1),
    "content/features/_index.md": section("Features", "features/run/"),
    "content/features/feat-01.md": record(
        "feature",
        'id = "FEAT-01"\nacceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]',
        taxonomies=f"[taxonomies]\nrequirements = {ALL_REQUIREMENTS}\nelements = [\"ctx.operator\"]",
        top='slug = "run"',
        body=PROSE + TAKEAWAYS + 'See {{ <ref id="ADR-0001" /> }} and {{ <ref id="ctx.sauron" /> }}.\n',
    ),
    "content/decisions/_index.md": section("Decisions", "decisions/adr-0001/"),
    "content/decisions/adr-0001.md": record(
        "adr",
        'id = "ADR-0001"\nstatus = "accepted"\ndate = 2026-01-11\ndated_by = "commit"\nrules = ["README.md#some-heading"]',
        taxonomies='[taxonomies]\nrequirements = ["REQ-F-001"]\nelements = ["ctx.sauron"]',
        body=ADR_BODY,
    ),
    "content/security/_index.md": section("Security", "security/threats/thr-001/"),
    "content/security/known-gaps.md": narrative(body=PROSE + "Known: THR-002 is not mitigated.\n"),
    "content/security/threats/_index.md": section("Threats", "security/threats/thr-001/"),
    "content/security/threats/thr-001.md": record(
        "threat",
        'id = "THR-001"\nboundary = "TB-1"\nstride = ["T", "I"]\nlikelihood = "low"\nimpact = "high"\nstatus = "mitigated"',
        taxonomies='[taxonomies]\nelements = ["ctx.sauron"]',
    ),
    "content/security/threats/thr-002.md": record(
        "threat",
        'id = "THR-002"\nboundary = "TB-5"\nstride = "I"\nstatus = "accepted-gap"',
        taxonomies='[taxonomies]\nelements = ["ctx.sauron"]',
    ),
    "content/security/controls/_index.md": section("Controls", "security/controls/ctl-001/"),
    "content/security/controls/ctl-001.md": record(
        "control",
        'id = "CTL-001"\nstatus = "implemented"',
        taxonomies='[taxonomies]\nthreats = ["THR-001"]\nelements = ["ctx.sauron"]',
    ),
    "content/architecture/_index.md": section("Architecture", "architecture/context/"),
    "content/architecture/context.md": record(
        "view",
        'view = "c1"\ndiagram = "c1-context"\n' + ELEMENTS,
        body=PROSE + '{{ <diagram src="c1-context" alt="Context" /> }}\n'
        + "See [the readme](https://github.com/Delfimarime/sauron/blob/main/README.md#some-heading).\n",
    ),
    "diagrams/model.puml": (
        "!procedure $ctx_operator()\nPerson(ctx_operator, \"Operator\", \"runs\")\n!endprocedure\n"
        "!procedure $ctx_sauron()\nSystem(ctx_sauron, \"Sauron\", \"tests\")\n!endprocedure\n"
    ),
    "diagrams/style.puml": "skinparam shadowing false\n",
    "diagrams/c1-context.puml": "@startuml\n!include model.puml\n$ctx_operator()\n$ctx_sauron()\n"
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

    def replace(self, rel: str, old: str, new: str) -> None:
        path = self.root / rel
        content = path.read_text(encoding="utf-8")
        assert old in content, f"{old!r} not in {rel}"
        path.write_text(content.replace(old, new), encoding="utf-8")

    def remove(self, rel: str) -> None:
        (self.root / rel).unlink()

    def move(self, rel: str, to: str) -> None:
        self.write(to, (self.root / rel).read_text(encoding="utf-8"))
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

    def test_valid_tree_passes_every_rule(self):
        self.assertEqual(self.run_rules(), [])

    def test_an_empty_site_passes(self):
        for rel in list(VALID):
            if rel != "config.toml":
                self.tree.remove(rel)
        self.assertEqual(self.run_rules(), [])

    def test_r1(self):
        feature = "content/features/feat-01.md"
        req = "content/requirements/functional/req-f-001.md"
        threat = "content/security/threats/thr-001.md"
        view = "content/architecture/context.md"
        catalogue = "content/requirements/catalogue.md"
        ctl = "content/security/controls/ctl-001.md"
        cases = [
            ("no front matter", feature, None, "no front matter", None),
            ("unknown top-level key", feature, "slug = ", "unknown front matter key 'colour'", 'colour = "red"\nslug = '),
            ("unknown extra key", feature, 'id = "FEAT-01"', "unknown extra key 'colour'", 'id = "FEAT-01"\ncolour = "red"'),
            ("missing required key", feature, 'id = "FEAT-01"', "extra.id is required", ""),
            ("bad value", req, 'priority = "must"', "extra.priority must be one of", 'priority = "urgent"'),
            ("bad audience", feature, '["developer"]', "audience must be a list of", '["developer", "boss"]'),
            ("an audience Sauron does not have", feature, '["developer"]', "audience must be a list of", '["scenario-author"]'),
            ("bad level", feature, 'level = "detail"', "level must be one of", 'level = "deep"'),
            ("bad kind", feature, 'kind = "feature"', "kind must be one of", 'kind = "page"'),
            ("the decision kind is gone", feature, 'kind = "feature"', "kind must be one of", 'kind = "decision"'),
            ("short lead", feature, LEAD, "description (the lead) must be 20 to 240", 'description = "Too short"'),
            ("feature without slug", feature, 'slug = "run"\n', "slug is required for a feature", ""),
            ("feature without requirements", feature, f"requirements = {ALL_REQUIREMENTS}\n", "needs 1+ IDs", ""),
            ("feature with an empty requirements list", feature, f"requirements = {ALL_REQUIREMENTS}", "taxonomy 'requirements' needs 1+ IDs", "requirements = []"),
            ("feature without elements", feature, 'elements = ["ctx.operator"]', "taxonomy 'elements' needs 1+ IDs", "elements = []"),
            ("the adrs taxonomy is gone", feature, 'elements = ["ctx.operator"]', "taxonomy 'adrs' is not allowed", 'elements = ["ctx.operator"]\nadrs = ["ADR-0001"]'),
            ("requirement writes a link", req, '[extra]', "writes no links", '[taxonomies]\nelements = ["ctx.sauron"]\n[extra]'),
            ("requirement keeps origin", req, 'area = "report"', "unknown extra key 'origin'", 'area = "report"\norigin = "spec"'),
            ("requirement keeps reviewed", req, 'area = "report"', "unknown extra key 'reviewed'", 'area = "report"\nreviewed = true'),
            ("a requirement with a status is refused", req, 'area = "report"', "unknown extra key 'status'", 'area = "report"\nstatus = "implemented"'),
            ("a requirement with a status that is not converted", req, 'priority = "must"', "unknown extra key 'status'", 'priority = "must"\nstatus = "verified"'),
            ("verified_by is gone from a requirement", req, 'area = "report"', "unknown extra key 'verified_by'", 'area = "report"\nverified_by = "cli/README.md"'),
            ("a requirement without criteria", req, criteria("REQ-F-001", 1, 2), "extra.criteria is required for kind requirement", ""),
            ("a requirement without an area", req, 'area = "report"\n', "extra.area is required", ""),
            ("a feature accepts a list", feature, 'acceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]', "extra.acceptance must be a list of criterion IDs", 'acceptance = "REQ-F-001.1"'),
            ("a feature accepts strings", feature, 'acceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]', "extra.acceptance must be a list of criterion IDs", "acceptance = [1]"),
            ("acceptance is only for a feature", req, 'area = "report"', "unknown extra key 'acceptance' for kind requirement", 'area = "report"\nacceptance = ["REQ-F-001.1"]'),
            ("criteria belong to a requirement", feature, 'id = "FEAT-01"', "unknown extra key 'criteria' for kind feature", 'id = "FEAT-01"\n' + criteria("FEAT-01", 1)),
            ("an unlisted listing", catalogue, 'listing = "requirements"', "listing must be one of", 'listing = "tests"'),
            ("cases on a feature", feature, 'level = "detail"', "unknown extra key 'cases'", 'level = "detail"\ncases = []'),
            ("cases on a narrative", catalogue, 'listing = "requirements"', "unknown extra key 'cases'", 'listing = "requirements"\ncases = []'),
            ("the cases listing is gone", catalogue, 'listing = "requirements"', "listing must be one of requirements, threats", 'listing = "cases"'),
            ("the coverage listing is gone", catalogue, 'listing = "requirements"', "listing must be one of requirements, threats", 'listing = "coverage"'),
            ("page without weight", feature, "weight = 1", "weight is required", ""),
            ("sort_by on a page", feature, "weight = 1", "only allowed in a section _index.md", 'weight = 1\nsort_by = "weight"'),
            ("draft that is not a flag", feature, "weight = 1", "draft must be true or false", 'weight = 1\ndraft = "yes"'),
            ("render on a page", feature, "weight = 1", "render is only allowed in a section _index.md", "weight = 1\nrender = false"),
            ("redirect_to on a page", feature, "weight = 1", "redirect_to is only allowed in a section _index.md", 'weight = 1\nredirect_to = "x/"'),
            ("unknown listing", catalogue, 'listing = "requirements"', "listing must be one of", 'listing = "pages"'),
            ("listing on a feature", feature, 'level = "detail"', "unknown extra key 'listing'", 'level = "detail"\nlisting = "requirements"'),
            ("menu is gone", catalogue, 'listing = "requirements"', "unknown extra key 'menu'", 'listing = "requirements"\nmenu = "index-only"'),
            ("threat without stride", threat, 'stride = ["T", "I"]\n', "extra.stride is required", ""),
            ("bad stride letter", threat, '["T", "I"]', "must be S, T, R, I, D or E", '["T", "X"]'),
            ("bad likelihood", threat, 'likelihood = "low"', "extra.likelihood must be one of", 'likelihood = "rare"'),
            ("implemented_in is gone from a control", ctl, 'status = "implemented"', "unknown extra key 'implemented_in'", 'status = "implemented"\nimplemented_in = ["cli/README.md"]'),
            ("verified_by is gone from a control", ctl, 'status = "implemented"', "unknown extra key 'verified_by'", 'status = "implemented"\nverified_by = "cli/README.md"'),
            ("a control without elements", ctl, 'elements = ["ctx.sauron"]', "taxonomy 'elements' needs 1+ IDs", "elements = []"),
            ("a planned control is gone", "content/security/controls/ctl-001.md", 'status = "implemented"', "extra.status must be one of implemented, partial", 'status = "planned"'),
            ("an adr keeps reviewed", "content/decisions/adr-0001.md", 'dated_by = "commit"', "unknown extra key 'reviewed'", 'dated_by = "commit"\nreviewed = false'),
            ("view without elements", view, ELEMENTS, "defines its elements", ""),
            ("element missing a key", view, 'name = "Operator"\n', "element ctx.operator: 'name' must be a non-empty string", ""),
            ("element unknown key", view, 'type = "Person"', "element ctx.operator: unknown key 'colour'", 'type = "Person"\ncolour = "red"'),
            ("element without a role", view, 'role = "Runs scenarios"\n', "element ctx.operator: 'role' must be a non-empty string", ""),
            ("element keeps does", view, 'role = "Runs scenarios"', "element ctx.operator: 'does' is refused", 'role = "Runs scenarios"\ndoes = "Runs"'),
            ("element keeps technology", view, 'type = "Person"', "element ctx.operator: 'technology' is refused", 'type = "Person"\ntechnology = "Go"'),
            ("element details that is not a string", view, 'details = "Go, one binary."', "element ctx.sauron: 'details' must be a string", "details = 3"),
            ("element page that does not exist", view, 'details = "Go, one binary."', "element ctx.sauron: page architecture/nowhere.md is not a view page", 'details = "Go, one binary."\npage = "architecture/nowhere.md"'),
            ("element page that is not a view", view, 'details = "Go, one binary."', "element ctx.sauron: page story.md is not a view page", 'details = "Go, one binary."\npage = "story.md"'),
        ]
        for name, file, old, fragment, new in cases:
            with self.subTest(name):
                self.setUp()
                if new is None:
                    self.tree.write(file, "# no front matter\n")
                else:
                    self.tree.replace(file, old, new)
                self.assertFires("R1", file, fragment)
        with self.subTest("draft, optional ratings and a catalogue listing are known"):
            self.setUp()
            self.tree.replace(feature, "weight = 1", "weight = 1\ndraft = false")
            self.tree.replace("content/security/threats/thr-002.md", 'status = "accepted-gap"', 'status = "accepted-gap"\nlikelihood = "high"\nimpact = "low"')
            self.assertEqual(self.run_rules(["R1"]), [])
        with self.subTest("a view that is no element page may define none"):
            self.setUp()
            self.tree.write("content/architecture/containers/sauron-cli.md", record("view", 'view = "c2"\ndiagram = "c1-context"'))
            self.assertEqual(self.run_rules(["R1"]), [])
        with self.subTest("an element names an existing view as its page"):
            self.setUp()
            self.tree.write("content/architecture/containers/sauron-cli.md", record("view", 'view = "c2"\ndiagram = "c1-context"'))
            self.tree.replace(view, 'details = "Go, one binary."', 'page = "architecture/containers/sauron-cli.md"')
            self.assertEqual(self.run_rules(["R1"]), [])
        with self.subTest("the threats listing is known"):
            self.setUp()
            self.tree.replace(catalogue, 'listing = "requirements"', 'listing = "threats"')
            self.assertEqual(self.run_rules(["R1"]), [])
        with self.subTest("a page that defines elements needs them"):
            self.setUp()
            self.tree.write(f"{CLI_WORKFLOWS}/running-a-book.md", record("view", 'view = "c3"\ndiagram = "c1-context"'))
            self.assertFires("R1", f"{CLI_WORKFLOWS}/running-a-book.md", "defines its elements")
        with self.subTest("a section _index.md needs no [extra]"):
            self.setUp()
            self.assertEqual(self.run_rules(["R1"]), [])

    def test_r2(self):
        req = "content/requirements/functional/req-f-001.md"
        adr = "content/decisions/adr-0001.md"
        cases = [
            ("duplicate", lambda t: t.replace("content/security/threats/thr-002.md", 'id = "THR-002"', 'id = "THR-001"'), "content/security/threats/thr-002.md", "is already defined"),
            ("no scheme", lambda t: t.replace(req, 'id = "REQ-F-001"', 'id = "REQ-001"'), req, "matches no ID scheme"),
            ("the DEC scheme is gone", lambda t: t.replace(adr, 'id = "ADR-0001"', 'id = "DEC-001"'), adr, "matches no ID scheme"),
            ("not the file name", lambda t: t.replace(req, 'id = "REQ-F-001"', 'id = "REQ-F-002"'), req, "must be defined in content/requirements/functional/req-f-002.md"),
            ("an adr lives in decisions/", lambda t: t.move(adr, "content/decisions/adr/adr-0001.md"), "content/decisions/adr/adr-0001.md", "must be defined in content/decisions/adr-0001.md"),
            ("wrong digits", lambda t: t.replace("content/features/feat-01.md", 'id = "FEAT-01"', 'id = "FEAT-001"'), "content/features/feat-01.md", "needs a 2-digit number"),
            ("wrong kind", lambda t: t.replace("content/features/feat-01.md", 'id = "FEAT-01"', 'id = "ADR-0002"'), "content/features/feat-01.md", "belongs to a adr page"),
            ("bad non-functional scheme", lambda t: t.replace(f"{QUALITY_ATTRIBUTES}/nfr-sec-001.md", 'id = "NFR-SEC-001"', 'id = "NFR-XXX-001"'), f"{QUALITY_ATTRIBUTES}/nfr-sec-001.md", "NFR-XXX-001 matches no ID scheme"),
            ("the usability scheme is gone", lambda t: t.replace(f"{QUALITY_ATTRIBUTES}/nfr-sec-001.md", 'id = "NFR-SEC-001"', 'id = "NFR-USE-001"'), f"{QUALITY_ATTRIBUTES}/nfr-sec-001.md", "NFR-USE-001 matches no ID scheme"),
            ("a constraint among the quality attributes", lambda t: t.move(f"{CONSTRAINTS}/nfr-prt-001.md", f"{QUALITY_ATTRIBUTES}/nfr-prt-001.md"), f"{QUALITY_ATTRIBUTES}/nfr-prt-001.md", f"NFR-PRT-001 must be defined in {CONSTRAINTS}/nfr-prt-001.md"),
            ("a quality attribute among the constraints", lambda t: t.move(f"{QUALITY_ATTRIBUTES}/nfr-sec-001.md", f"{CONSTRAINTS}/nfr-sec-001.md"), f"{CONSTRAINTS}/nfr-sec-001.md", f"NFR-SEC-001 must be defined in {QUALITY_ATTRIBUTES}/nfr-sec-001.md"),
            ("a non-functional requirement outside its folders", lambda t: t.move(f"{CONSTRAINTS}/nfr-prt-001.md", f"{NON_FUNCTIONAL}/nfr-prt-001.md"), f"{NON_FUNCTIONAL}/nfr-prt-001.md", f"NFR-PRT-001 must be defined in {CONSTRAINTS}/nfr-prt-001.md"),
            ("the old quality folder is no folder of a set", lambda t: t.move(f"{QUALITY_ATTRIBUTES}/nfr-sec-001.md", "content/requirements/quality/nfr-sec-001.md"), "content/requirements/quality/nfr-sec-001.md", f"NFR-SEC-001 must be defined in {QUALITY_ATTRIBUTES}/nfr-sec-001.md"),
            ("element with a hyphen", lambda t: t.replace("content/architecture/context.md", "ctx.operator", "ctx.my-operator"), "content/architecture/context.md", "matches no ID scheme"),
            ("element on the wrong page", lambda t: t.replace("content/architecture/context.md", 'id = "ctx.operator"', 'id = "ctr.operator"'), "content/architecture/context.md", "ctr.operator must be defined in content/architecture/containers/overview.md"),
            ("a run component on its workflow page", lambda t: t.replace("content/architecture/context.md", 'id = "ctx.operator"', 'id = "cmp.run.pipeline"'), "content/architecture/context.md", f"cmp.run.pipeline must be defined in {CLI_WORKFLOWS}/running-a-book.md"),
            ("a step component on its workflow page", lambda t: t.replace("content/architecture/context.md", 'id = "ctx.operator"', 'id = "cmp.int.executor"'), "content/architecture/context.md", f"cmp.int.executor must be defined in {CLI_WORKFLOWS}/executing-a-step.md"),
            ("a host component on its workflow page", lambda t: t.replace("content/architecture/context.md", 'id = "ctx.operator"', 'id = "cmp.host.registry"'), "content/architecture/context.md", f"cmp.host.registry must be defined in {CLI_WORKFLOWS}/hosting-plugins.md"),
            ("an SDK component on its workflow page", lambda t: t.replace("content/architecture/context.md", 'id = "ctx.operator"', 'id = "cmp.sdk.extension"'), "content/architecture/context.md", "cmp.sdk.extension must be defined in content/architecture/containers/sauron-plugin/serving-a-plugin-call.md"),
            ("a run component on the old component page", lambda t: t.write("content/architecture/components/cli-run-pipeline.md", record("view", 'view = "c3"\ndiagram = "c1-context"\n[[extra.elements]]\nid = "cmp.run.pipeline"\nname = "Pipeline"\ntype = "Component"\nrole = "Runs"')), "content/architecture/components/cli-run-pipeline.md", f"cmp.run.pipeline must be defined in {CLI_WORKFLOWS}/running-a-book.md"),
            ("a criterion defined twice", lambda t: t.replace("content/requirements/functional/req-f-001.md", 'id = "REQ-F-001.2"', 'id = "REQ-F-001.1"'), "content/requirements/functional/req-f-001.md", "REQ-F-001.1 is already defined"),
            ("a criterion of another requirement", lambda t: t.replace("content/requirements/functional/req-f-001.md", 'id = "REQ-F-001.2"', 'id = "NFR-SEC-001.2"'), "content/requirements/functional/req-f-001.md", f"NFR-SEC-001.2 must be defined in {QUALITY_ATTRIBUTES}/nfr-sec-001.md"),
            ("a criterion of a requirement no page defines", lambda t: t.replace("content/requirements/functional/req-f-001.md", 'id = "REQ-F-001.2"', 'id = "REQ-F-002.1"'), "content/requirements/functional/req-f-001.md", "REQ-F-002.1 must be defined in content/requirements/functional/req-f-002.md"),
            ("a criterion with a one-digit requirement number", lambda t: t.replace("content/requirements/functional/req-f-001.md", 'id = "REQ-F-001.2"', 'id = "REQ-F-1.2"'), "content/requirements/functional/req-f-001.md", "REQ-F-1.2 needs a 3-digit number"),
            ("a criterion in no scheme", lambda t: t.replace("content/requirements/functional/req-f-001.md", 'id = "REQ-F-001.2"', 'id = "AC-001.2"'), "content/requirements/functional/req-f-001.md", "AC-001.2 matches no ID scheme"),
            ("a criterion without a number", lambda t: t.replace("content/requirements/functional/req-f-001.md", 'id = "REQ-F-001.2"', 'id = "REQ-F-001."'), "content/requirements/functional/req-f-001.md", "REQ-F-001. matches no ID scheme"),
            ("a criterion on a feature", lambda t: t.replace("content/features/feat-01.md", 'id = "FEAT-01"', 'id = "FEAT-01"\n' + criteria("REQ-F-001", 3)), "content/features/feat-01.md", "REQ-F-001.3 belongs to a requirement page"),
            ("a test case ID", lambda t: t.replace("content/story.md", 'kind = "narrative"', 'kind = "narrative"\nid = "ITC-001"'), "content/story.md", "ITC-001 matches no ID scheme"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R2", file, fragment)

    def test_r2_allows_a_gap_in_the_numbers(self):
        self.tree.remove("content/security/threats/thr-001.md")
        self.tree.replace("content/security/controls/ctl-001.md", "THR-001", "THR-002")
        self.assertEqual(self.run_rules(["R2"]), [])

    def test_r2_allows_a_gap_in_the_criteria(self):
        self.tree.replace("content/requirements/functional/req-f-001.md", 'id = "REQ-F-001.2"', 'id = "REQ-F-001.7"')
        self.assertEqual(self.run_rules(["R2"]), [])

    def test_r2_puts_each_scheme_in_its_folder(self):
        for rid, folder in (
            ("REQ-F-001", "content/requirements/functional"),
            *((f"NFR-{q}-001", QUALITY_ATTRIBUTES) for q in ("SEC", "OBS", "REL", "PRF", "MNT")),
            *((f"NFR-{q}-001", CONSTRAINTS) for q in ("PRT", "SUP")),
        ):
            with self.subTest(rid):
                self.assertEqual(check.expected_file(rid), ("requirement", f"{folder[len('content/'):]}/{rid.lower()}.md"))
                self.assertEqual(check.expected_file(f"{rid}.4"), check.expected_file(rid))
        for rid in ("ITC-001", "NFR-USE-001", "NFR-USE-001.1"):
            with self.subTest(rid):
                self.assertIsNone(check.expected_file(rid))

    def test_r3(self):
        feature = "content/features/feat-01.md"
        adr = "content/decisions/adr-0001.md"
        cases = [
            ("taxonomy", lambda t: t.replace(feature, '"NFR-SEC-001"', '"NFR-SEC-009"'), feature, "NFR-SEC-009 is not defined"),
            ("element taxonomy", lambda t: t.replace(feature, '"ctx.operator"', '"ctx.nobody"'), feature, "ctx.nobody is not defined"),
            ("wrong taxonomy type", lambda t: t.replace(feature, 'elements = ["ctx.operator"]', 'elements = ["REQ-F-001"]'), feature, "REQ-F-001 is not a elements ID"),
            ("ref", lambda t: t.replace(feature, '<ref id="ADR-0001"', '<ref id="ADR-0099"'), feature, '<ref id="ADR-0099" />'),
            ("supersedes", lambda t: t.replace(adr, 'dated_by = "commit"', 'dated_by = "commit"\nsupersedes = ["ADR-0042"]'), adr, "ADR-0042 is not defined"),
            ("a ref to a criterion that does not exist", lambda t: t.replace(feature, '<ref id="ADR-0001"', '<ref id="REQ-F-001.9"'), feature, '<ref id="REQ-F-001.9" />'),
            ("a ref to a test case", lambda t: t.replace(feature, '<ref id="ADR-0001"', '<ref id="ITC-001"'), feature, '<ref id="ITC-001" />'),
            ("a criterion in the requirements taxonomy", lambda t: t.replace(feature, '"NFR-SEC-001", "NFR-PRT-001"]', '"NFR-SEC-001", "NFR-PRT-001", "REQ-F-001.1"]'), feature, "taxonomy 'requirements': REQ-F-001.1 is a criterion, not a requirement ID"),
            ("a criterion in the requirements taxonomy of an adr", lambda t: t.replace(adr, 'requirements = ["REQ-F-001"]', 'requirements = ["REQ-F-001.1"]'), adr, "taxonomy 'requirements': REQ-F-001.1 is a criterion, not a requirement ID"),
            ("an undefined requirement criterion", lambda t: t.replace(feature, '"NFR-SEC-001.1"', '"NFR-SEC-001.9"'), feature, "acceptance: NFR-SEC-001.9 is not defined by any page"),
            ("an acceptance entry that is a requirement", lambda t: t.replace(feature, '"NFR-SEC-001.1"', '"NFR-SEC-001"'), feature, "acceptance: NFR-SEC-001 is not a criterion ID"),
            ("an acceptance entry that is an element", lambda t: t.replace(feature, '"NFR-SEC-001.1"', '"ctx.sauron"'), feature, "acceptance: ctx.sauron is not a criterion ID"),
            ("a criterion of a requirement the feature does not list", lambda t: t.replace(feature, 'requirements = ["REQ-F-001", "NFR-SEC-001", "NFR-PRT-001"]', 'requirements = ["REQ-F-001", "NFR-PRT-001"]'), feature, "acceptance: NFR-SEC-001.1 is a criterion of NFR-SEC-001, which this feature does not list"),
            ("an acceptance entry of a test case", lambda t: t.replace(feature, '"NFR-SEC-001.1"', '"ITC-001"'), feature, "acceptance: ITC-001 is not a criterion ID"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R3", file, fragment)
        with self.subTest("a ref to a criterion resolves"):
            self.setUp()
            self.tree.replace(feature, '<ref id="ADR-0001"', '<ref id="REQ-F-001.2"')
            self.assertEqual(self.run_rules(["R3"]), [])
        with self.subTest("a ref to a criterion of another page resolves"):
            self.setUp()
            self.tree.replace(feature, '<ref id="ADR-0001"', '<ref id="NFR-PRT-001.1"')
            self.assertEqual(self.run_rules(["R3"]), [])
        with self.subTest("a feature may accept nothing"):
            self.setUp()
            self.tree.replace(feature, 'acceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]', "acceptance = []")
            self.assertEqual(self.run_rules(["R3"]), [])
        with self.subTest("a feature that has no acceptance"):
            self.setUp()
            self.tree.replace(feature, '\nacceptance = ["REQ-F-001.1", "NFR-SEC-001.1"]', "")
            self.assertEqual(self.run_rules(["R3"]), [])

    def test_r4(self):
        feature = "content/features/feat-01.md"
        req = "content/requirements/functional/req-f-001.md"
        sec = f"{QUALITY_ATTRIBUTES}/nfr-sec-001.md"
        prt = f"{CONSTRAINTS}/nfr-prt-001.md"
        both = f"requirements = {ALL_REQUIREMENTS}"
        ctl = "content/security/controls/ctl-001.md"
        cases = [
            ("functional not in a feature", lambda t: t.replace(feature, both, 'requirements = ["NFR-SEC-001", "NFR-PRT-001"]'), req, "REQ-F-001 is not in the requirements of any feature"),
            ("functional linked only from a control", lambda t: (t.replace(feature, both, 'requirements = ["NFR-SEC-001", "NFR-PRT-001"]'), t.replace(ctl, 'threats = ["THR-001"]', 'threats = ["THR-001"]\nrequirements = ["REQ-F-001"]')), req, "REQ-F-001 is not in the requirements of any feature"),
            ("a quality attribute not linked", lambda t: t.replace(feature, both, 'requirements = ["REQ-F-001", "NFR-PRT-001"]'), sec, "NFR-SEC-001 is not in the requirements"),
            ("a constraint not linked", lambda t: t.replace(feature, both, 'requirements = ["REQ-F-001", "NFR-SEC-001"]'), prt, "NFR-PRT-001 is not in the requirements"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R4", file, fragment)
        for name, requirements in (("a quality attribute", "NFR-SEC-001"), ("a constraint", "NFR-PRT-001")):
            with self.subTest(f"{name} linked from a control"):
                self.setUp()
                self.tree.replace(feature, both, 'requirements = ["REQ-F-001", "NFR-SEC-001", "NFR-PRT-001"]'.replace(f', "{requirements}"', ""))
                self.tree.replace(ctl, 'threats = ["THR-001"]', f'threats = ["THR-001"]\nrequirements = ["{requirements}"]')
                self.assertEqual(self.run_rules(["R4"]), [])
            with self.subTest(f"{name} linked from an ADR"):
                self.setUp()
                self.tree.replace(feature, both, 'requirements = ["REQ-F-001", "NFR-SEC-001", "NFR-PRT-001"]'.replace(f', "{requirements}"', ""))
                self.tree.replace("content/decisions/adr-0001.md", 'requirements = ["REQ-F-001"]', f'requirements = ["REQ-F-001", "{requirements}"]')
                self.assertEqual(self.run_rules(["R4"]), [])
        with self.subTest("runs only under complete"):
            self.setUp()
            self.tree.replace(feature, both, 'requirements = ["NFR-SEC-001", "NFR-PRT-001"]')
            self.assertEqual(self.run_rules(["R4"], complete=False), [])
            self.assertNotEqual(self.run_rules(["R4"], complete=True), [])

    def test_r5(self):
        adr = "content/decisions/adr-0001.md"
        cases = [
            ("status", 'status = "accepted"', 'status = "approved"', "status must be one of"),
            ("no date", "date = 2026-01-11\n", "", "date must be a date"),
            ("bad date", "date = 2026-01-11", 'date = "yesterday"', "date must be a date"),
            ("dated_by", 'dated_by = "commit"', 'dated_by = "guess"', 'dated_by must be "commit" or "writing"'),
            ("superseded but not named", 'status = "accepted"', 'status = "superseded"', "ADR-0001 is superseded but no ADR names it"),
            ("a heading is missing", "## Consequences", "## Outcome", "no text under '## Consequences'"),
            ("a heading is empty", f"## Alternatives considered\n\n{PROSE}", "## Alternatives considered\n", "no text under '## Alternatives considered'"),
            ("a heading is only in a fenced block", "## Decision", "```\n## Decision\n```\n## Other", "no text under '## Decision'"),
        ]
        for name, old, new, fragment in cases:
            with self.subTest(name):
                self.setUp()
                self.tree.replace(adr, old, new)
                self.assertFires("R5", adr, fragment)
        for name, filler in (("a lone sub-heading", "### None yet\n"), ("only an HTML comment", "<!-- the user fills this in at U2 -->\n")):
            with self.subTest(f"{name} is no text"):
                self.setUp()
                self.tree.replace(adr, f"## Alternatives considered\n\n{PROSE}", f"## Alternatives considered\n\n{filler}")
                self.assertFires("R5", adr, "no text under '## Alternatives considered'")
        with self.subTest("a draft may leave every heading empty"):
            self.setUp()
            self.tree.replace(adr, "weight = 1", "weight = 1\ndraft = true")
            self.tree.replace(adr, f"## Alternatives considered\n\n{PROSE}", "## Alternatives considered\n")
            self.assertEqual(self.run_rules(["R5"]), [])
        with self.subTest("a subheading's text is under its heading"):
            self.setUp()
            self.tree.replace(adr, f"## Decision\n\n{PROSE}", "## Decision\n\n### Detail\n\nText.\n")
            self.assertEqual(self.run_rules(["R5"]), [])
        with self.subTest("superseded and named"):
            self.setUp()
            self.tree.replace(adr, 'status = "accepted"', 'status = "superseded"')
            self.tree.write(
                "content/decisions/adr-0002.md",
                record(
                    "adr",
                    'id = "ADR-0002"\nstatus = "accepted"\ndate = "2026-02-01"\ndated_by = "writing"\nsupersedes = ["ADR-0001"]',
                    taxonomies='[taxonomies]\nelements = ["ctx.sauron"]',
                    body=ADR_BODY,
                ),
            )
            self.assertEqual(self.run_rules(["R5"]), [])

    @staticmethod
    def too_many_elements(tree):
        extra = range(12)
        tree.replace("diagrams/c1-context.puml", "$ctx_sauron()", "".join(f"$x{i}()\n" for i in extra) + "$ctx_sauron()")
        tree.replace("diagrams/model.puml", "!procedure $ctx_sauron()", "".join(f'System(x{i}, "X", "x")\n' for i in extra) + "!procedure $ctx_sauron()")

    def test_r6(self):
        view = "content/architecture/context.md"
        puml = "diagrams/c1-context.puml"
        cases = [
            ("model alias without an element", lambda t: t.replace("diagrams/model.puml", "!procedure $ctx_sauron()", 'Person(ctx_ghost, "Ghost", "x")\n!procedure $ctx_sauron()'), "diagrams/model.puml", "ctx_ghost is defined in the model"),
            ("element without a model alias", lambda t: t.replace("diagrams/model.puml", 'System(ctx_sauron, "Sauron", "tests")', ""), view, "element ctx.sauron has no alias ctx_sauron"),
            ("Rel endpoint undefined", lambda t: t.replace(puml, "ctx_sauron, \"uses\"", "ctx_nowhere, \"uses\""), puml, "Rel endpoint ctx_nowhere"),
            ("element never called", lambda t: t.replace(puml, "$ctx_operator()\n", ""), view, "element ctx.operator is not called by any view"),
            ("more than 13 elements", self.too_many_elements, puml, "shows 14 elements, at most 13"),
            ("Rel endpoint not shown in the view", lambda t: t.replace(puml, "$ctx_operator()\n", ""), puml, "Rel endpoint ctx_operator is not shown in this view"),
            ("element macro written in a view", lambda t: t.replace(puml, "$ctx_sauron()", '$ctx_sauron()\nSystem(ctx_x, "X", "x")'), puml, "defines ctx_x itself"),
            ("element macros count toward the limit", lambda t: t.replace(puml, "$ctx_sauron()", "$ctx_sauron()\n" + "".join(f'System_Ext(x{i}, "X", "x")\n' for i in range(12))), puml, "shows 14 elements, at most 13"),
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
            self.tree.replace(view, ELEMENTS, "")
            self.assertEqual(self.run_rules(["R6"]), [])
        with self.subTest("comments are ignored"):
            self.setUp()
            self.tree.replace(puml, "$ctx_sauron()", "$ctx_sauron()\n' Rel(ctx_sauron, ctx_ghost, \"x\")\n/' Rel(ctx_a, ctx_b, \"x\") '/")
            self.assertEqual(self.run_rules(["R6"]), [])

    @staticmethod
    def uncontrolled(tree):
        tree.replace("content/security/controls/ctl-001.md", "THR-001", "THR-002")
        tree.replace("content/security/threats/thr-002.md", 'status = "accepted-gap"', 'status = "mitigated"')

    def test_r7(self):
        gap = "content/security/threats/thr-002.md"
        cases = [
            ("uncontrolled and not a gap", self.uncontrolled, "content/security/threats/thr-001.md", "THR-001 is in the threats of no control and is not an accepted-gap"),
            ("gap not on known-gaps", lambda t: t.replace("content/security/known-gaps.md", "THR-002", "nothing"), gap, "known-gaps.md does not reference"),
            ("gap without known-gaps", lambda t: t.remove("content/security/known-gaps.md"), gap, "known-gaps.md does not reference"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R7", file, fragment)

    def test_r8(self):
        story = "content/story.md"
        cases = [
            ("no lead", lambda t: t.replace(story, LEAD, 'description = "  "'), story, "no lead"),
            ("no audience", lambda t: t.replace(story, 'audience = ["developer"]', "audience = []"), story, "no audience"),
            ("no level", lambda t: t.replace(story, 'level = "detail"', ""), story, "no level"),
            ("no takeaways on a narrative", lambda t: t.replace(story, "{% <takeaways> %}", "{% <callout kind=\"note\"> %}"), story, "no takeaways block"),
            ("no takeaways on a feature", lambda t: t.replace("content/features/feat-01.md", "{% <takeaways> %}", "{% <callout kind=\"note\"> %}"), "content/features/feat-01.md", "no takeaways block"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R8", file, fragment)
        with self.subTest("a view needs no takeaways, whatever its level"):
            self.setUp()
            self.assertEqual(self.run_rules(["R8"]), [])
            self.tree.replace("content/architecture/context.md", 'level = "detail"', 'level = "overview"')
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
        view = "content/architecture/context.md"
        cases = [
            ("missing puml", lambda t: t.replace(view, '<diagram src="c1-context"', '<diagram src="c9-missing"'), view, "diagrams/c9-missing.puml does not exist"),
            ("missing extra.diagram", lambda t: t.replace(view, 'diagram = "c1-context"', 'diagram = "c9-missing"'), view, "extra.diagram: diagrams/c9-missing.puml does not exist"),
            ("unused view", lambda t: t.write("diagrams/c2-containers.puml", "@startuml\n@enduml\n"), "diagrams/c2-containers.puml", "no page shows this view"),
            ("orphaned svg", lambda t: t.write("static/diagrams/c9-old.svg", "<svg/>\n"), "static/diagrams/c9-old.svg", "no diagrams/c9-old.puml"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R9", file, fragment)

    def test_r10(self):
        view = "content/architecture/context.md"
        link = "https://github.com/Delfimarime/sauron/blob/main/"
        cases = [
            ("body link to a missing file", lambda t: t.replace(view, link + "README.md#some-heading", link + "gone.md"), view, "gone.md does not exist"),
            ("body link with a bad anchor", lambda t: t.replace(view, "#some-heading)", "#nowhere)"), view, "no heading with the anchor #nowhere"),
            ("rules", lambda t: t.replace("content/decisions/adr-0001.md", "README.md#some-heading", "README.md#missing"), "content/decisions/adr-0001.md", "#missing"),
            ("a rule that is a missing file", lambda t: t.replace("content/decisions/adr-0001.md", 'rules = ["README.md#some-heading"]', 'rules = ["cli/x.go"]'), "content/decisions/adr-0001.md", "cli/x.go does not exist"),
            ("source", lambda t: t.replace(view, 'source = "README.md#some-heading"', 'source = "nope/"'), view, "nope/ does not exist"),
            ("absolute path", lambda t: t.replace(view, 'source = "README.md#some-heading"', 'source = "/README.md"'), view, "must be a path relative to the repository root"),
            ("repository URL in another case", lambda t: t.replace(view, link + "README.md#some-heading", "https://github.com/delfimarime/sauron/blob/main/nope.go"), view, "nope.go does not exist"),
            ("relative link out of the site", lambda t: t.replace("content/story.md", "- one point", "- one point [x](../../cli/NOPE.md)"), "content/story.md", "relative link ../../cli/NOPE.md"),
            ("relative link to a page", lambda t: t.replace("content/story.md", "- one point", "- one point [x](../next/)"), "content/story.md", "relative link ../next/"),
            ("root-relative link", lambda t: t.replace("content/story.md", "- one point", "- one point [x](/cli/README.md)"), "content/story.md", "relative link /cli/README.md"),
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
            self.tree.replace("content/decisions/adr-0001.md", 'rules = ["README.md#some-heading"]', 'rules = ["cli", "cli/x.go#anchor"]')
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
        req = "content/requirements/functional/req-f-001.md"
        for key in ("given", "when", "then"):
            with self.subTest(f"a criterion's {key}"):
                self.setUp()
                self.tree.replace(req, f'{key} = "', f'{key} = "TBD ')
                self.assertFires("R11", req, "placeholder")
        with self.subTest("a criterion that names an identifier in code"):
            self.setUp()
            self.tree.replace(req, 'then = "it exits zero"', 'then = "`context.TODO` is never called"')
            self.assertEqual(self.run_rules(["R11"]), [])
        with self.subTest("a criterion that says what a release never says"):
            self.setUp()
            self.tree.replace(req, 'then = "it exits zero"', 'then = "it is reverse-engineered"')
            self.assertFires("R11", req, "a release page never says")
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
        decision = "content/decisions/adr-0001.md"
        cases = [
            ("a source line in the body", lambda t: t.replace(story, "- one point", "- one point, see cli/run.go:42 for it"), story, "run.go:42' refers to a line of source"),
            ("a line anchor", lambda t: t.replace(story, "- one point", "- one point, see cli/run.go#L10 for it"), story, "run.go#L10'"),
            ("a line anchor in a link", lambda t: t.replace(story, "- one point", "- [x](https://github.com/Delfimarime/sauron/blob/main/cli/run.go#L10-L12)"), story, "run.go#L10'"),
            ("a source line in inline code", lambda t: t.replace(story, "- one point", "- one point, see `cli/run.go:42` for it"), story, "run.go:42'"),
            ("a source line in the title", lambda t: t.replace(story, 'title = "A title"', 'title = "Why run.go:7"'), story, "run.go:7'"),
            ("a source line in the lead", lambda t: t.replace(story, LEAD, 'description = "The lead points at check.py:12 for the rule."'), story, "check.py:12'"),
            ("a source line in an extra string", lambda t: t.replace(decision, 'rules = ["README.md#some-heading"]', 'rules = ["README.md#some-heading", "go.mod:3"]'), decision, "go.mod:3'"),
            ("a source line in an element", lambda t: t.replace("content/architecture/context.md", 'role = "Tests"', 'role = "Tests, see x.yaml:9"'), "content/architecture/context.md", "x.yaml:9'"),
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
            self.tree.write("content/extend/_index.md", section("Extend", "extend/minimal-plugin/"))
            self.tree.write("content/extend/minimal-plugin.md", narrative(body=PROSE + "```go\nfmt.Println()\n```\n```proto\nmessage A {}\n```\n"))
            self.assertEqual(self.run_rules(["R12"]), [])
        with self.subTest("a source line is still refused under content/extend/"):
            self.setUp()
            self.tree.write("content/extend/minimal-plugin.md", narrative(body=PROSE + "See run.go:3.\n"))
            self.assertFires("R12", "content/extend/minimal-plugin.md", "run.go:3'")

    def test_r13(self):
        index = "content/use/_index.md"
        cases = [
            ("a description", lambda t: t.replace(index, "weight = 1", "weight = 1\n" + LEAD), "'description' is not allowed in a section _index.md"),
            ("an [extra] table", lambda t: t.write(index, section("Use", "use/vocabulary/").replace("+++\n", "+++\n", 1).rstrip("\n").removesuffix("+++") + '[extra]\nkind = "narrative"\n+++\n'), "'extra' is not allowed in a section _index.md"),
            ("a template", lambda t: t.replace(index, "weight = 1", 'weight = 1\ntemplate = "section.html"'), "'template' is not allowed in a section _index.md"),
            ("a draft flag", lambda t: t.replace(index, "weight = 1", "weight = 1\ndraft = true"), "'draft' is not allowed in a section _index.md"),
            ("a body", lambda t: t.write(index, section("Use", "use/vocabulary/") + "Some text.\n"), "a section _index.md must have no body"),
            ("render true", lambda t: t.replace(index, "render = false", "render = true"), "render must be false"),
            ("render a string", lambda t: t.replace(index, "render = false", 'render = "false"'), "render must be false"),
            ("no render", lambda t: t.replace(index, "render = false\n", ""), "'render' is missing"),
            ("no redirect_to", lambda t: t.replace(index, 'redirect_to = "use/vocabulary/"\n', ""), "'redirect_to' is missing"),
            ("an empty redirect_to", lambda t: t.replace(index, 'redirect_to = "use/vocabulary/"', 'redirect_to = ""'), "redirect_to must name the section's first page"),
            ("no sort_by", lambda t: t.replace(index, 'sort_by = "weight"\n', ""), "'sort_by' is missing"),
            ("a sort_by other than weight", lambda t: t.replace(index, 'sort_by = "weight"', 'sort_by = "title"'), 'sort_by must be "weight"'),
            ("no weight", lambda t: t.replace(index, "weight = 1\n", ""), "'weight' is missing"),
            ("a nested section", lambda t: t.replace("content/security/threats/_index.md", "render = false", "render = true"), "render must be false"),
        ]
        for name, mutate, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R13", index if "nested" not in name else "content/security/threats/_index.md", fragment)
        with self.subTest("a section beside a page of the same URL is an ordinary section"):
            self.setUp()
            containers = "content/architecture/containers"
            self.tree.write(f"{containers}/sauron-cli.md", record("view", 'view = "c2"\ndiagram = "c1-context"'))
            self.tree.write(f"{containers}/sauron-cli/_index.md", section("Sauron CLI", "architecture/containers/sauron-cli/running-a-book/"))
            self.assertEqual(self.run_rules(["R1", "R13"]), [])
            self.tree.replace(f"{containers}/sauron-cli/_index.md", "render = false", "render = true")
            self.assertFires("R13", f"{containers}/sauron-cli/_index.md", "render must be false")
        with self.subTest("the root _index.md is not a section"):
            self.setUp()
            self.assertEqual(self.run_rules(["R13"]), [])
        with self.subTest("a section fault is reported by R13 only, once"):
            self.setUp()
            self.tree.replace(index, "render = false", 'render = "false"')
            self.tree.replace(index, 'redirect_to = "use/vocabulary/"', 'redirect_to = ""')
            self.tree.replace(index, 'sort_by = "weight"', 'sort_by = "title"\ntemplate = ""\ncolour = "red"')
            self.assertEqual(self.run_rules(["R1"]), [])
            self.assertEqual(len(self.run_rules(["R13"])), 5)
        with self.subTest("a whitespace-only body is no body"):
            self.setUp()
            self.tree.write(index, section("Use", "use/vocabulary/") + "\n  \n")
            self.assertEqual(self.run_rules(["R13"]), [])

    def test_r14(self):
        story = "content/story.md"
        short = "Only a few words here.\n"
        with self.subTest("a short body"):
            self.setUp()
            self.tree.replace(story, PROSE, short)
            self.assertFires("R14", story, "the body has")
        with self.subTest("an empty body"):
            self.setUp()
            self.tree.write("content/use/vocabulary.md", narrative(body=""))
            self.assertFires("R14", "content/use/vocabulary.md", "the body has 0 words")
        with self.subTest("headings and component tags do not count"):
            self.setUp()
            padding = "# " + "word " * 30 + '\n{{ <ref id="ADR-0001" /> }}\n{% <callout kind="note" extra="' + "word " * 30 + '"> %}\n{% </callout> %}\n'
            self.tree.write("content/use/vocabulary.md", narrative(body=short + padding))
            self.assertFires("R14", "content/use/vocabulary.md", "the body has 5 words")
        with self.subTest("an HTML comment does not count"):
            self.setUp()
            self.tree.write("content/use/vocabulary.md", narrative(body="## Heading\n\n<!-- " + "word " * 25 + "-->\n<!--\n" + "word " * 25 + "\n-->\n" + short))
            self.assertFires("R14", "content/use/vocabulary.md", "the body has 5 words")
        with self.subTest("a bullet inside a block component counts"):
            self.setUp()
            self.tree.write("content/use/vocabulary.md", narrative(body=f"{short}{TAKEAWAYS}"))
            self.assertFires("R14", "content/use/vocabulary.md", "the body has 7 words")
        with self.subTest("a draft is exempt"):
            self.setUp()
            self.tree.write("content/use/vocabulary.md", page('kind = "narrative"\naudience = ["developer"]\nlevel = "reference"', top="draft = true", body=""))
            self.assertEqual(self.run_rules(["R14"]), [])
        with self.subTest("a page that says draft = false is not exempt"):
            self.setUp()
            self.tree.write("content/use/vocabulary.md", page('kind = "narrative"\naudience = ["developer"]\nlevel = "reference"', top="draft = false", body=short))
            self.assertFires("R14", "content/use/vocabulary.md", "the body has")
        with self.subTest("twenty words pass"):
            self.setUp()
            self.tree.write("content/use/vocabulary.md", narrative(body=" ".join(["word"] * 20) + "\n"))
            self.assertEqual(self.run_rules(["R14"]), [])
        with self.subTest("nineteen words fail"):
            self.setUp()
            self.tree.write("content/use/vocabulary.md", narrative(body=" ".join(["word"] * 19) + "\n"))
            self.assertFires("R14", "content/use/vocabulary.md", "the body has 19 words")
        with self.subTest("the root page is counted"):
            self.setUp()
            self.tree.replace("content/_index.md", PROSE, "")
            self.assertFires("R14", "content/_index.md", "the body has 0 words")
        with self.subTest("a section _index.md is not counted"):
            self.setUp()
            self.assertEqual(self.run_rules(["R14"]), [])

    def test_r15(self):
        story = "content/story.md"
        view = "content/architecture/context.md"
        adr = "content/decisions/adr-0001.md"
        link = "https://github.com/Delfimarime/sauron/blob/main/"
        cases = [
            ("a link to a Go file", lambda t: t.replace(story, "- one point", f"- [x]({link}cli/internal/run.go)"), story, "cli/internal/run.go points at code"),
            ("a link to a Go file, with an anchor", lambda t: t.replace(story, "- one point", f"- [x]({link}cli/run.go#symbol)"), story, "cli/run.go#symbol points at code"),
            ("a link to a test file", lambda t: t.replace(story, "- one point", f"- [x]({link}cli/run_test.go)"), story, "cli/run_test.go points at code"),
            ("a link to a package directory", lambda t: t.replace(story, "- one point", "- [x](https://github.com/Delfimarime/sauron/tree/main/cli/internal)"), story, "cli/internal points at code"),
            ("a link to a fixture", lambda t: t.replace(story, "- one point", f"- [x]({link}integration-test/testdata/a.feature)"), story, "a.feature points at code"),
            ("a rule that is a Go file", lambda t: t.replace(adr, 'rules = ["README.md#some-heading"]', 'rules = ["cli/x.go"]'), adr, "cli/x.go points at code"),
            ("an element source that is a directory", lambda t: t.replace(view, 'source = "README.md#some-heading"', 'source = "cli/internal/"'), view, "cli/internal/ points at code"),
            ("a Go file named in the body", lambda t: t.replace(story, "- one point", "- see secret_mask.go for it"), story, "'secret_mask.go' names code"),
            ("a Go file named in inline code", lambda t: t.replace(story, "- one point", "- see `secret_mask.go` for it"), story, "'secret_mask.go' names code"),
            ("a test function named in the body", lambda t: t.replace(story, "- one point", "- TestSecretMask checks it"), story, "'TestSecretMask' names code"),
            ("a Go file named in the title", lambda t: t.replace(story, 'title = "A title"', 'title = "About run.go"'), story, "'run.go' names code"),
            ("a Go file named in the lead", lambda t: t.replace(story, LEAD, 'description = "The lead says registry.go is where it sits."'), story, "'registry.go' names code"),
            ("a Go file named in a criterion's when", lambda t: t.replace("content/requirements/functional/req-f-001.md", 'when = "`sauron run` ends"', 'when = "main.go runs"'), "content/requirements/functional/req-f-001.md", "'main.go' names code"),
            ("a test function named in a criterion's then", lambda t: t.replace("content/requirements/functional/req-f-001.md", 'then = "it exits zero"', 'then = "TestRun passes"'), "content/requirements/functional/req-f-001.md", "'TestRun' names code"),
            ("a Go file named in an element's details", lambda t: t.replace(view, 'details = "Go, one binary."', 'details = "Built in main.go."'), view, "'main.go' names code"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R15", file, fragment)
        passes = [
            ("a link to a README with an anchor", f"- [x]({link}README.md#some-heading)"),
            ("a link to a CONSTITUTION file", f"- [x]({link}cli/CONSTITUTION.md)"),
            ("a link to a contract", f"- [x]({link}plugin-sdk/extension.proto)"),
            ("a package and a type named", "- the `plugin` package and its Registry type, not a file"),
            ("a word that merely looks like one", "- the Test plan, a Tester, a go command and a .go suffix"),
            ("a Go file in a fenced block", "- one point\n\n```text\nsecret_mask.go TestSecretMask\n```\n"),
        ]
        for name, text in passes:
            with self.subTest(name):
                self.setUp()
                self.tree.replace(story, "- one point", text)
                self.assertEqual(self.run_rules(["R15"]), [])
        with self.subTest("a rule that is a README passes"):
            self.setUp()
            self.assertEqual(self.run_rules(["R15"]), [])
        with self.subTest("a Go file is named under content/extend/"):
            self.setUp()
            self.tree.write("content/extend/_index.md", section("Extend", "extend/minimal-plugin/"))
            self.tree.write("content/extend/minimal-plugin.md", narrative(body=PROSE + "Write main.go and run TestMain.\n```go\nfmt.Println()\n```\n"))
            self.assertEqual(self.run_rules(["R15"]), [])
        with self.subTest("a link to a Go file is still refused under content/extend/"):
            self.setUp()
            self.tree.write("content/extend/minimal-plugin.md", narrative(body=PROSE + f"[x]({link}cli/run.go)\n"))
            self.assertFires("R15", "content/extend/minimal-plugin.md", "cli/run.go points at code")

    def test_r16(self):
        req = "content/requirements/functional/req-f-001.md"
        nfr = f"{QUALITY_ATTRIBUTES}/nfr-sec-001.md"
        constraint = f"{CONSTRAINTS}/nfr-prt-001.md"
        first = 'id = "REQ-F-001.1"\ngiven = "a feature file whose scenario passes"\n'
        cases = [
            ("no criteria", req, criteria("REQ-F-001", 1, 2), "needs 1+ [[extra.criteria]] tables", ""),
            ("no criteria on a quality attribute", nfr, criteria("NFR-SEC-001", 1), "needs 1+ [[extra.criteria]] tables", ""),
            ("no criteria on a constraint", constraint, criteria("NFR-PRT-001", 1), "needs 1+ [[extra.criteria]] tables", ""),
            ("an empty list of criteria", req, criteria("REQ-F-001", 1, 2), "needs 1+ [[extra.criteria]] tables", "criteria = []\n"),
            ("criteria that are not tables", req, criteria("REQ-F-001", 1, 2), "extra.criteria must be an array of tables", "criteria = [1]\n"),
            ("no given", req, 'given = "a feature file whose scenario passes"\n', "criterion REQ-F-001.1: 'given' must be a non-empty string", ""),
            ("no when", req, 'when = "`sauron run` ends"\n', "criterion REQ-F-001.1: 'when' must be a non-empty string", ""),
            ("no then", req, 'then = "it exits zero"\n', "criterion REQ-F-001.1: 'then' must be a non-empty string", ""),
            ("an empty then", req, 'then = "it exits zero"', "criterion REQ-F-001.1: 'then' must be a non-empty string", 'then = ""'),
            ("a blank then", req, 'then = "it exits zero"', "criterion REQ-F-001.1: 'then' must be a non-empty string", 'then = "  "'),
            ("a then that is a list", req, 'then = "it exits zero"', "criterion REQ-F-001.1: 'then' must be a non-empty string", 'then = ["it exits zero"]'),
            ("a given that is a number", req, 'given = "a feature file whose scenario passes"', "criterion REQ-F-001.1: 'given' must be a non-empty string", "given = 3"),
            ("no id", req, 'id = "REQ-F-001.1"\n', "criterion #1: 'id' must be a non-empty string", ""),
            ("a fifth key", req, 'then = "it exits zero"', "criterion REQ-F-001.1: unknown key 'checked_by'", 'then = "it exits zero"\nchecked_by = "a case"'),
            ("a name key", req, 'then = "it exits zero"', "criterion REQ-F-001.1: unknown key 'name'", 'then = "it exits zero"\nname = "Exit"'),
            ("id is not the first key", req, first, "criterion REQ-F-001.1: 'id' is its first key", 'given = "a feature file whose scenario passes"\nid = "REQ-F-001.1"\n'),
            ("the id of another requirement", req, 'id = "REQ-F-001.2"', "criterion NFR-SEC-001.2: id must be REQ-F-001.<n>", 'id = "NFR-SEC-001.2"'),
            ("an id that is the requirement's own", req, 'id = "REQ-F-001.2"', "criterion REQ-F-001: id must be REQ-F-001.<n>", 'id = "REQ-F-001"'),
            ("an id with a leading zero", req, 'id = "REQ-F-001.2"', "criterion REQ-F-001.02: id must be REQ-F-001.<n>", 'id = "REQ-F-001.02"'),
            ("an id with the number zero", req, 'id = "REQ-F-001.1"', "criterion REQ-F-001.0: id must be REQ-F-001.<n>", 'id = "REQ-F-001.0"'),
            ("numbers that do not increase", req, 'id = "REQ-F-001.1"', "criterion REQ-F-001.2: its number must be above the previous criterion's", 'id = "REQ-F-001.3"'),
            ("numbers that repeat", req, 'id = "REQ-F-001.2"', "criterion REQ-F-001.1: its number must be above the previous criterion's", 'id = "REQ-F-001.1"'),
            ("an id of a constraint's criterion that is another's", constraint, 'id = "NFR-PRT-001.1"', "criterion NFR-SEC-001.1: id must be NFR-PRT-001.<n>", 'id = "NFR-SEC-001.1"'),
        ]
        for name, file, old, fragment, new in cases:
            with self.subTest(name):
                self.setUp()
                self.tree.replace(file, old, new)
                self.assertFires("R16", file, fragment)
        with self.subTest("a gap in the numbers is allowed"):
            self.setUp()
            self.tree.replace(req, 'id = "REQ-F-001.2"', 'id = "REQ-F-001.9"')
            self.assertEqual(self.run_rules(["R16"]), [])
        with self.subTest("the numbers need not start at one"):
            self.setUp()
            self.tree.replace(req, 'id = "REQ-F-001.1"', 'id = "REQ-F-001.5"')
            self.tree.replace(req, 'id = "REQ-F-001.2"', 'id = "REQ-F-001.6"')
            self.assertEqual(self.run_rules(["R16"]), [])
        with self.subTest("a criterion carries markdown and a period inside a sentence"):
            self.setUp()
            self.tree.replace(req, 'then = "it exits zero"', 'then = "it prints `a.b` and exits zero"')
            self.assertEqual(self.run_rules(["R16"]), [])
        with self.subTest("only a requirement is checked"):
            self.setUp()
            self.tree.replace("content/features/feat-01.md", 'id = "FEAT-01"', 'id = "FEAT-01"\n' + criteria("FEAT-01", 1))
            self.assertEqual(self.run_rules(["R16"]), [])
        with self.subTest("a status and a case are no business of R16"):
            self.setUp()
            self.tree.replace(req, 'area = "report"', 'area = "report"\nstatus = "verified"\ncases = []')
            self.assertEqual(self.run_rules(["R16"]), [])

    def test_r17(self):
        view = "content/architecture/context.md"
        story = "content/story.md"
        cases = [
            ("a takeaways block on a view", lambda t: t.replace(view, "See [the readme]", TAKEAWAYS + "See [the readme]"), view, "no takeaways block"),
            ("a Legend heading", lambda t: t.replace(view, "See [the readme]", "## Legend\n\nBoxes.\n\nSee [the readme]"), view, "no 'Legend' heading"),
            ("a Relationships heading", lambda t: t.replace(view, "See [the readme]", "### relationships\n\nSee [the readme]"), view, "no 'relationships' heading"),
            ("a Notes heading", lambda t: t.replace(view, "See [the readme]", "## Notes ##\n\nSee [the readme]"), view, "no 'Notes' heading"),
            ("a Zoom heading", lambda t: t.replace(view, "See [the readme]", "## Zoom\n\nSee [the readme]"), view, "no 'Zoom' heading"),
            ("a From | To table", lambda t: t.replace(view, "See [the readme]", "| From | To | Label |\n|---|---|---|\n| a | b | c |\n\nSee [the readme]"), view, "no From | To table"),
            ("a From | To table without outer pipes", lambda t: t.replace(view, "See [the readme]", "From | To\n--- | ---\na | b\n\nSee [the readme]"), view, "no From | To table"),
            ("an element ID in the body", lambda t: t.replace(story, "- one point", "- one point about ctx.sauron"), story, "'ctx.sauron' is an element ID"),
            ("an element ID in the title", lambda t: t.replace(story, 'title = "A title"', 'title = "About cmp.host.registry"'), story, "'cmp.host.registry' is an element ID"),
            ("an element ID in the lead", lambda t: t.replace(story, LEAD, 'description = "The lead says ctr.cli is where it runs."'), story, "'ctr.cli' is an element ID"),
            ("an element ID in the body of a view", lambda t: t.replace(view, "See [the readme]", "Also ctx.operator.\n\nSee [the readme]"), view, "'ctx.operator' is an element ID"),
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
            self.tree.replace(view, "See [the readme]", "## Elements\n\n| Element | Type | Role | Details |\n|---|---|---|---|\n\n## Notation\n\nSee [the readme]")
            self.assertEqual(self.run_rules(["R17"]), [])
        with self.subTest("a Legend heading in a fenced block passes"):
            self.setUp()
            self.tree.replace(view, "See [the readme]", "```text\n## Legend\n```\n\nSee [the readme]")
            self.assertEqual(self.run_rules(["R17"]), [])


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

    def test_only_runs_the_named_rules(self):
        self.tree.replace("content/story.md", "- one point", "- TODO")
        self.assertEqual(self.main("--only", "R7,R12")[0], 0)
        self.assertEqual(self.main("--only", "R11")[0], 1)

    def test_only_rejects_an_unknown_rule(self):
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as raised:
            self.main("--only", "R18")
        self.assertEqual(raised.exception.code, 2)

    def test_only_accepts_the_last_rules(self):
        self.assertEqual(self.main("--only", "R12,R13,R14,R15,R16,R17"), (0, ""))

    def test_only_r4_needs_complete(self):
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as raised:
            self.main("--only", "R4")
        self.assertEqual(raised.exception.code, 2)
        self.assertEqual(self.main("--only", "R4", "--complete"), (0, ""))

    def test_list_ids_prints_records_and_elements_one_per_line(self):
        code, out = self.main("--list-ids")
        self.assertEqual(code, 0)
        self.assertEqual(
            sorted(out.split()),
            sorted([
                "REQ-F-001", "REQ-F-001.1", "REQ-F-001.2", "NFR-SEC-001", "NFR-SEC-001.1", "NFR-PRT-001", "NFR-PRT-001.1",
                "FEAT-01", "ADR-0001", "THR-001", "THR-002", "CTL-001", "ctx.operator", "ctx.sauron",
            ]),
        )

    def test_list_ids_prints_no_test_case_and_each_criterion_once(self):
        ids = self.main("--list-ids")[1].split()
        self.assertEqual([i for i in ids if i.startswith("ITC-")], [])
        self.assertEqual(len(ids), len(set(ids)))

    def test_list_ids_repeats_a_duplicate_criterion_so_uniq_finds_it(self):
        self.tree.replace("content/requirements/functional/req-f-001.md", 'id = "REQ-F-001.2"', 'id = "REQ-F-001.1"')
        self.assertEqual(self.main("--list-ids")[1].split().count("REQ-F-001.1"), 2)

    def test_list_ids_repeats_a_duplicate_so_uniq_finds_it(self):
        self.tree.replace("content/security/threats/thr-002.md", 'id = "THR-002"', 'id = "THR-001"')
        self.assertEqual(self.main("--list-ids")[1].split().count("THR-001"), 2)

    def test_complete_turns_on_r4(self):
        self.tree.replace("content/features/feat-01.md", f"requirements = {ALL_REQUIREMENTS}", 'requirements = ["NFR-SEC-001", "NFR-PRT-001"]')
        self.tree.replace("content/features/feat-01.md", '"REQ-F-001.1", ', "")
        self.assertEqual(self.main()[0], 0)
        code, out = self.main("--complete")
        self.assertEqual(code, 1)
        self.assertRegex(out, r"^R4 content/requirements/functional/req-f-001\.md: ")


if __name__ == "__main__":
    unittest.main()
