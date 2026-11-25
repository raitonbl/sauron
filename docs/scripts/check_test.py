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


def page(extra: str, top: str = "", taxonomies: str = "", body: str = "", weight: bool = True) -> str:
    return (
        f'+++\ntitle = "A title"\n{LEAD}\n{"weight = 1" if weight else ""}\n{top}\n'
        f"{taxonomies}\n[extra]\n{extra}\n+++\n{body}"
    )


def narrative(level: str = "reference", body: str = "") -> str:
    return page(f'kind = "narrative"\naudience = ["developer"]\nlevel = "{level}"', body=body)


def record(kind: str, extra: str, taxonomies: str = "", top: str = "", body: str = "") -> str:
    return page(f'kind = "{kind}"\naudience = ["developer"]\nlevel = "detail"\n{extra}', top, taxonomies, body)


TAKEAWAYS = "{% <takeaways> %}\n- one point\n{% </takeaways> %}\n"
ELEMENTS = (
    '[[extra.elements]]\nid = "ctx.operator"\nname = "Operator"\ntype = "Person"\ndoes = "Runs scenarios"\n'
    '[[extra.elements]]\nid = "ctx.sauron"\nname = "Sauron"\ntype = "System"\ntechnology = "Go"\ndoes = "Tests"\n'
    'source = "README.md#some-heading"\n'
)

# A tree that passes every rule, including the gap rule of --complete.
VALID = {
    "config.toml": '[extra]\nrepository = "https://github.com/Delfimarime/sauron"\nproduct_version = "0.0.1"\n',
    "../cli/package.json": '{\n  "name": "sauron",\n  "version": "0.0.1"\n}\n',
    "../README.md": "# Title\n\n## Some heading\n\n```\n# not a heading\n```\n\n## Some heading\n",
    "content/_index.md": '+++\ntitle = "Sauron"\n' + LEAD + '\ntemplate = "landing.html"\n[extra]\nkind = "narrative"\n'
    'audience = ["developer"]\nlevel = "reference"\nlisting = "pages"\n+++\n',
    "content/story/_index.md": page(
        'kind = "narrative"\naudience = ["developer"]\nlevel = "reference"\nlisting = "pages"\nmenu = "index-only"',
        top='sort_by = "weight"',
    ),
    "content/story/01-problem.md": narrative("detail", TAKEAWAYS),
    "content/use/vocabulary.md": narrative(body="[The page](../../vocabulary/gitlab-ci/), [a view](../../diagrams/c1-context.svg).\n"),
    "static/diagrams/c1-context.svg": "<svg/>\n",
    "content/requirements/functional/req-f-001.md": record(
        "requirement",
        'id = "REQ-F-001"\narea = "report"\npriority = "must"\nstatus = "accepted"\norigin = "reverse-engineered"\n'
        'reviewed = false',
    ),
    "content/requirements/quality/nfr-sec-001.md": record(
        "requirement",
        'id = "NFR-SEC-001"\narea = "secrets"\npriority = "must"\nstatus = "implemented"\norigin = "spec"\n'
        'reviewed = true\nverified_by = "cli/README.md"',
    ),
    "content/features/feat-01.md": record(
        "feature",
        'id = "FEAT-01"\ntheme = "Running"\nstatus = "delivered"',
        taxonomies='[taxonomies]\nrequirements = ["REQ-F-001", "NFR-SEC-001"]\nelements = ["ctx.operator"]',
        top='slug = "run"',
        body=TAKEAWAYS + 'See {{ <ref id="ADR-0001" /> }} and {{ <ref id="ctx.sauron" /> }}.\n',
    ),
    "content/decisions/adr/adr-0001.md": record(
        "adr",
        'id = "ADR-0001"\nstatus = "accepted"\ndate = 2026-01-11\ndated_by = "commit"\nreviewed = false\n'
        'rules = ["README.md#some-heading"]',
        taxonomies='[taxonomies]\nrequirements = ["REQ-F-001"]\nelements = ["ctx.sauron"]',
    ),
    "content/decisions/code/dec-001.md": record(
        "decision",
        'id = "DEC-001"\nstatus = "accepted"\nrule = "README.md"',
        taxonomies='[taxonomies]\nadrs = ["ADR-0001"]',
    ),
    "content/security/known-gaps.md": narrative(body="Known: THR-002 is not mitigated.\n"),
    "content/security/threats/thr-001.md": record(
        "threat",
        'id = "THR-001"\nboundary = "TB-1"\nstride = ["T", "I"]\nlikelihood = "low"\nimpact = "high"\n'
        'status = "mitigated"',
        taxonomies='[taxonomies]\nelements = ["ctx.sauron"]',
    ),
    "content/security/threats/thr-002.md": record(
        "threat",
        'id = "THR-002"\nboundary = "TB-5"\nstride = "I"\nlikelihood = "low"\nimpact = "low"\nstatus = "accepted-gap"',
        taxonomies='[taxonomies]\nelements = ["ctx.sauron"]',
    ),
    "content/security/controls/ctl-001.md": record(
        "control",
        'id = "CTL-001"\nstatus = "implemented"\nimplemented_in = ["README.md#some-heading-1"]',
        taxonomies='[taxonomies]\nthreats = ["THR-001"]',
    ),
    "content/architecture/context.md": record(
        "view",
        'view = "c1"\ndiagram = "c1-context"\n' + ELEMENTS,
        body='{{ <diagram src="c1-context" alt="Context" /> }}\n' + TAKEAWAYS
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
        view = "content/architecture/context.md"
        cases = [
            ("no front matter", feature, None, "no front matter", None),
            ("unknown top-level key", feature, "slug = ", "unknown front matter key 'draft'", "draft = true\nslug = "),
            ("unknown extra key", feature, 'theme = "Running"', "unknown extra key 'colour'", 'theme = "Running"\ncolour = "red"'),
            ("missing required key", feature, 'theme = "Running"\n', "extra.theme is required", ""),
            ("bad value", feature, 'status = "delivered"', "extra.status must be one of", 'status = "done"'),
            ("bad audience", feature, '["developer"]', "audience must be a list of", '["developer", "boss"]'),
            ("bad level", feature, 'level = "detail"', "level must be one of", 'level = "deep"'),
            ("bad kind", feature, 'kind = "feature"', "kind must be one of", 'kind = "page"'),
            ("short lead", feature, LEAD, "description (the lead) must be 20 to 240", 'description = "Too short"'),
            ("feature without slug", feature, 'slug = "run"\n', "slug is required for a feature", ""),
            ("feature without requirements", feature, 'requirements = ["REQ-F-001", "NFR-SEC-001"]\n', "needs 1+ IDs", ""),
            ("taxonomy not allowed", feature, 'elements = ["ctx.operator"]', "taxonomy 'adrs' is not allowed", 'elements = ["ctx.operator"]\nadrs = ["ADR-0001"]'),
            ("requirement writes a link", "content/requirements/functional/req-f-001.md", '[extra]', "writes no links", '[taxonomies]\nelements = ["ctx.sauron"]\n[extra]'),
            ("verified without a test", "content/requirements/functional/req-f-001.md", 'status = "accepted"', "names its test", 'status = "verified"'),
            ("page without weight", feature, "weight = 1", "weight is required", ""),
            ("sort_by on a page", feature, "weight = 1", "only allowed in a section _index.md", 'weight = 1\nsort_by = "weight"'),
            ("unknown listing", "content/story/_index.md", 'listing = "pages"', "listing must be one of", 'listing = "all"'),
            ("unknown menu", "content/story/_index.md", 'menu = "index-only"', 'menu must be "index-only"', 'menu = "full"'),
            ("listing on a page", "content/story/01-problem.md", 'level = "detail"', "unknown extra key 'listing'", 'level = "detail"\nlisting = "pages"'),
            ("threat without stride", "content/security/threats/thr-001.md", 'stride = ["T", "I"]\n', "extra.stride is required", ""),
            ("bad stride letter", "content/security/threats/thr-001.md", '["T", "I"]', "must be S, T, R, I, D or E", '["T", "X"]'),
            ("implemented control without a place", "content/security/controls/ctl-001.md", 'implemented_in = ["README.md#some-heading-1"]', "names extra.implemented_in", ""),
            ("view without elements", view, ELEMENTS, "defines its elements", ""),
            ("element missing a key", view, 'name = "Operator"\n', "element ctx.operator: 'name' must be a non-empty string", ""),
            ("element unknown key", view, 'type = "Person"', "element ctx.operator: unknown key 'colour'", 'type = "Person"\ncolour = "red"'),
        ]
        for name, file, old, fragment, new in cases:
            with self.subTest(name):
                self.setUp()
                if new is None:
                    self.tree.write(file, "# no front matter\n")
                else:
                    self.tree.replace(file, old, new)
                self.assertFires("R1", file, fragment)

    def test_r2(self):
        req = "content/requirements/functional/req-f-001.md"
        cases = [
            ("duplicate", lambda t: t.replace("content/security/threats/thr-002.md", 'id = "THR-002"', 'id = "THR-001"'), "content/security/threats/thr-002.md", "is already defined"),
            ("no scheme", lambda t: t.replace(req, 'id = "REQ-F-001"', 'id = "REQ-001"'), req, "matches no ID scheme"),
            ("not the file name", lambda t: t.replace(req, 'id = "REQ-F-001"', 'id = "REQ-F-002"'), req, "must be defined in content/requirements/functional/req-f-002.md"),
            ("wrong digits", lambda t: t.replace("content/features/feat-01.md", 'id = "FEAT-01"', 'id = "FEAT-001"'), "content/features/feat-01.md", "needs a 2-digit number"),
            ("wrong kind", lambda t: t.replace("content/features/feat-01.md", 'id = "FEAT-01"', 'id = "ADR-0002"'), "content/features/feat-01.md", "belongs to a adr page"),
            ("bad quality", lambda t: t.replace("content/requirements/quality/nfr-sec-001.md", "NFR-SEC-001", "NFR-XXX-001"), "content/requirements/quality/nfr-sec-001.md", "matches no ID scheme"),
            ("element with a hyphen", lambda t: t.replace("content/architecture/context.md", "ctx.operator", "ctx.my-operator"), "content/architecture/context.md", "matches no ID scheme"),
            ("element on the wrong page", lambda t: t.replace("content/architecture/context.md", 'id = "ctx.operator"', 'id = "ctr.operator"'), "content/architecture/context.md", "ctr.operator must be defined in content/architecture/containers.md"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R2", file, fragment)

    def test_r2_gap_only_under_complete(self):
        self.tree.remove("content/security/threats/thr-001.md")
        self.tree.replace("content/security/controls/ctl-001.md", "THR-001", "THR-002")
        self.assertEqual(check.run(self.docs, ["R2"], complete=False), [])
        self.assertFires("R2", "content/security/threats", "THR is not numbered from 1 without a gap: missing 1")

    def test_r3(self):
        feature = "content/features/feat-01.md"
        cases = [
            ("taxonomy", lambda t: t.replace(feature, '"NFR-SEC-001"', '"NFR-SEC-009"'), feature, "NFR-SEC-009 is not defined"),
            ("element taxonomy", lambda t: t.replace(feature, '"ctx.operator"', '"ctx.nobody"'), feature, "ctx.nobody is not defined"),
            ("wrong taxonomy type", lambda t: t.replace(feature, 'elements = ["ctx.operator"]', 'elements = ["REQ-F-001"]'), feature, "REQ-F-001 is not a elements ID"),
            ("ref", lambda t: t.replace(feature, '<ref id="ADR-0001"', '<ref id="ADR-0099"'), feature, '<ref id="ADR-0099" />'),
            ("supersedes", lambda t: t.replace("content/decisions/adr/adr-0001.md", 'reviewed = false', 'reviewed = false\nsupersedes = ["ADR-0042"]'), "content/decisions/adr/adr-0001.md", "ADR-0042 is not defined"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R3", file, fragment)

    def test_r4(self):
        feature = "content/features/feat-01.md"
        req = "content/requirements/functional/req-f-001.md"
        cases = [
            ("functional not in a feature", lambda t: t.replace(feature, 'requirements = ["REQ-F-001", "NFR-SEC-001"]', 'requirements = ["NFR-SEC-001"]'), req, "REQ-F-001 is not in the requirements of any feature"),
            ("quality not linked", lambda t: t.replace(feature, 'requirements = ["REQ-F-001", "NFR-SEC-001"]', 'requirements = ["REQ-F-001"]'), "content/requirements/quality/nfr-sec-001.md", "NFR-SEC-001 is not in the requirements"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R4", file, fragment)
        with self.subTest("proposed is exempt"):
            self.setUp()
            self.tree.replace(feature, 'requirements = ["REQ-F-001", "NFR-SEC-001"]', 'requirements = ["NFR-SEC-001"]')
            self.tree.replace(req, 'status = "accepted"', 'status = "proposed"')
            self.assertEqual(self.run_rules(["R4"]), [])
        with self.subTest("quality linked from a control"):
            self.setUp()
            self.tree.replace(feature, 'requirements = ["REQ-F-001", "NFR-SEC-001"]', 'requirements = ["REQ-F-001"]')
            self.tree.replace("content/security/controls/ctl-001.md", 'threats = ["THR-001"]', 'threats = ["THR-001"]\nrequirements = ["NFR-SEC-001"]')
            self.assertEqual(self.run_rules(["R4"]), [])

    def test_r5(self):
        adr = "content/decisions/adr/adr-0001.md"
        cases = [
            ("status", 'status = "accepted"', 'status = "approved"', "status must be one of"),
            ("no date", "date = 2026-01-11\n", "", "date must be a date"),
            ("bad date", "date = 2026-01-11", 'date = "yesterday"', "date must be a date"),
            ("dated_by", 'dated_by = "commit"', 'dated_by = "guess"', 'dated_by must be "commit" or "writing"'),
            ("superseded but not named", 'status = "accepted"', 'status = "superseded"', "ADR-0001 is superseded but no ADR names it"),
        ]
        for name, old, new, fragment in cases:
            with self.subTest(name):
                self.setUp()
                self.tree.replace(adr, old, new)
                self.assertFires("R5", adr, fragment)
        with self.subTest("superseded and named"):
            self.setUp()
            self.tree.replace(adr, 'status = "accepted"', 'status = "superseded"')
            self.tree.write(
                "content/decisions/adr/adr-0002.md",
                record(
                    "adr",
                    'id = "ADR-0002"\nstatus = "accepted"\ndate = "2026-02-01"\ndated_by = "writing"\nreviewed = false\nsupersedes = ["ADR-0001"]',
                    taxonomies='[taxonomies]\nelements = ["ctx.sauron"]',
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
            ("more than 12 elements", self.too_many_elements, puml, "shows 14 elements, at most 12"),
            ("Rel endpoint not shown in the view", lambda t: t.replace(puml, "$ctx_operator()\n", ""), puml, "Rel endpoint ctx_operator is not shown in this view"),
            ("element macro written in a view", lambda t: t.replace(puml, "$ctx_sauron()", '$ctx_sauron()\nSystem(ctx_x, "X", "x")'), puml, "defines ctx_x itself"),
            ("element macros count toward the limit", lambda t: t.replace(puml, "$ctx_sauron()", "$ctx_sauron()\n" + "".join(f'System_Ext(x{i}, "X", "x")\n' for i in range(11))), puml, "shows 13 elements, at most 12"),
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
        story = "content/story/01-problem.md"
        cases = [
            ("no lead", lambda t: t.replace(story, LEAD, 'description = "  "'), story, "no lead"),
            ("no audience", lambda t: t.replace(story, 'audience = ["developer"]', "audience = []"), story, "no audience"),
            ("no level", lambda t: t.replace(story, 'level = "detail"', ""), story, "no level"),
            ("no takeaways on a narrative", lambda t: t.replace(story, "{% <takeaways> %}", "{% <callout kind=\"note\"> %}"), story, "no takeaways block"),
            ("no takeaways on a feature", lambda t: t.replace("content/features/feat-01.md", "{% <takeaways> %}", "{% <callout kind=\"note\"> %}"), "content/features/feat-01.md", "no takeaways block"),
            ("no takeaways on a view", lambda t: t.replace("content/architecture/context.md", "{% <takeaways> %}", "{% <callout kind=\"note\"> %}"), "content/architecture/context.md", "no takeaways block"),
        ]
        for name, mutate, file, fragment in cases:
            with self.subTest(name):
                self.setUp()
                mutate(self.tree)
                self.assertFires("R8", file, fragment)
        with self.subTest("a reference page needs no takeaways"):
            self.setUp()
            self.tree.replace(story, 'level = "detail"', 'level = "reference"')
            self.tree.replace(story, TAKEAWAYS, "")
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
            ("rules", lambda t: t.replace("content/decisions/adr/adr-0001.md", "README.md#some-heading", "README.md#missing"), "content/decisions/adr/adr-0001.md", "#missing"),
            ("rule", lambda t: t.replace("content/decisions/code/dec-001.md", 'rule = "README.md"', 'rule = "cli/x.go"'), "content/decisions/code/dec-001.md", "cli/x.go does not exist"),
            ("implemented_in", lambda t: t.replace("content/security/controls/ctl-001.md", "some-heading-1", "some-heading-2"), "content/security/controls/ctl-001.md", "#some-heading-2"),
            ("source", lambda t: t.replace(view, 'source = "README.md#some-heading"', 'source = "nope/"'), view, "nope/ does not exist"),
            ("absolute path", lambda t: t.replace(view, 'source = "README.md#some-heading"', 'source = "/README.md"'), view, "must be a path relative to the repository root"),
            ("repository URL in another case", lambda t: t.replace(view, link + "README.md#some-heading", "https://github.com/delfimarime/sauron/blob/main/nope.go"), view, "nope.go does not exist"),
            ("relative link out of the site", lambda t: t.replace("content/story/01-problem.md", "- one point", "- one point [x](../../../cli/NOPE.md)"), "content/story/01-problem.md", "relative link ../../../cli/NOPE.md"),
            ("relative link to a page", lambda t: t.replace("content/story/01-problem.md", "- one point", "- one point [x](../02-next/)"), "content/story/01-problem.md", "relative link ../02-next/"),
            ("root-relative link", lambda t: t.replace("content/story/01-problem.md", "- one point", "- one point [x](/cli/README.md)"), "content/story/01-problem.md", "relative link /cli/README.md"),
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
            self.tree.replace("content/decisions/code/dec-001.md", 'rule = "README.md"', 'rule = ["cli", "cli/x.go#L1"]')
            self.assertEqual(self.run_rules(["R10"]), [])

    def test_r11(self):
        story = "content/story/01-problem.md"
        for word in ("TODO", "TBD", "Lorem ipsum"):
            with self.subTest(word):
                self.setUp()
                self.tree.replace(story, "- one point", f"- one point {word}")
                self.assertFires("R11", story, "placeholder")
        with self.subTest("the lead too"):
            self.setUp()
            self.tree.replace(story, LEAD, 'description = "A lead sentence that says TODO and is long."')
            self.assertFires("R11", story, "placeholder")
        with self.subTest("a word that merely contains one"):
            self.setUp()
            self.tree.replace(story, "- one point", "- the tbdx, mastodon and dolorem words")
            self.assertEqual(self.run_rules(["R11"]), [])
        with self.subTest("an identifier in code"):
            self.setUp()
            self.tree.replace(story, "- one point", "- forbidigo bans `context.TODO`\n\n```go\nctx := context.TODO()\n```\n")
            self.assertEqual(self.run_rules(["R11"]), [])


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
        self.tree.replace("content/story/01-problem.md", "- one point", "- TODO")
        code, out = self.main()
        self.assertEqual(code, 1)
        self.assertRegex(out, r"^R11 content/story/01-problem\.md: .*TODO")

    def test_only_runs_the_named_rules(self):
        self.tree.replace("content/story/01-problem.md", "- one point", "- TODO")
        self.assertEqual(self.main("--only", "R4,R7")[0], 0)
        self.assertEqual(self.main("--only", "R11")[0], 1)

    def test_only_rejects_an_unknown_rule(self):
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as raised:
            self.main("--only", "R12")
        self.assertEqual(raised.exception.code, 2)

    def test_list_ids_prints_records_and_elements_one_per_line(self):
        code, out = self.main("--list-ids")
        self.assertEqual(code, 0)
        self.assertEqual(
            sorted(out.split()),
            sorted(["REQ-F-001", "NFR-SEC-001", "FEAT-01", "ADR-0001", "DEC-001", "THR-001", "THR-002", "CTL-001", "ctx.operator", "ctx.sauron"]),
        )

    def test_list_ids_repeats_a_duplicate_so_uniq_finds_it(self):
        self.tree.replace("content/security/threats/thr-002.md", 'id = "THR-002"', 'id = "THR-001"')
        self.assertEqual(self.main("--list-ids")[1].split().count("THR-001"), 2)

    def test_complete_turns_on_the_gap_rule(self):
        self.tree.remove("content/security/threats/thr-001.md")
        self.tree.replace("content/security/controls/ctl-001.md", "THR-001", "THR-002")
        self.assertEqual(self.main()[0], 0)
        self.assertEqual(self.main("--complete")[0], 1)


if __name__ == "__main__":
    unittest.main()
