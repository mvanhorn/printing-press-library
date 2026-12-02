#!/usr/bin/env python3
from __future__ import annotations

import json
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

import verify_attribution as verifier


class AttributionVerifierTest(unittest.TestCase):
    CREATOR_ROOT = "library/other/example"

    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="verify-attribution-"))
        self.addCleanup(lambda: shutil.rmtree(self.tmp))
        self.old_root = verifier.REPO_ROOT
        verifier.REPO_ROOT = self.tmp
        self.git("init", "-q")
        self.git("config", "user.email", "test@example.com")
        self.git("config", "user.name", "Test User")

    def tearDown(self) -> None:
        verifier.REPO_ROOT = self.old_root

    def git(self, *args: str) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            ["git", *args],
            cwd=self.tmp,
            check=True,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )

    def write(self, rel: str, content: str) -> None:
        path = self.tmp / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content)

    def write_manifest(self, root: str, **overrides: object) -> None:
        data = {
            "api_name": Path(root).name,
            "cli_name": f"{Path(root).name}-pp-cli",
            "printer": "tmchow",
            "printer_name": "Trevin Chow",
        }
        data.update(overrides)
        self.write(f"{root}/.printing-press.json", json.dumps(data))

    def commit_base_with_stale_manifest(self) -> str:
        self.write_manifest("library/search/google-search-console", printer_name="")
        self.write("library/search/google-search-console/README.md", "# Google Search Console\n")
        self.git("add", ".")
        self.git("commit", "-m", "base")
        return self.git("rev-parse", "HEAD").stdout.strip()

    def commit(self, message: str) -> str:
        self.git("add", ".")
        self.git("commit", "-m", message)
        return self.git("rev-parse", "HEAD").stdout.strip()

    def creator_manifest(self, *, handle_only: bool = False) -> dict[str, object]:
        creator = {"handle": "original-creator"}
        manifest: dict[str, object] = {
            "api_name": "example",
            "cli_name": "example-pp-cli",
            "creator": creator,
            "owner": "original-creator",
            "printer": "original-creator",
        }
        if not handle_only:
            creator["name"] = "Original Creator"
            manifest["printer_name"] = "Original Creator"
        return manifest

    def write_creator(self, *, handle_only: bool = False) -> None:
        self.write(
            f"{self.CREATOR_ROOT}/.printing-press.json",
            json.dumps(self.creator_manifest(handle_only=handle_only)),
        )
        author = "original-creator" if handle_only else "Original Creator"
        self.write(f"{self.CREATOR_ROOT}/SKILL.md", f'---\nname: pp-example\nauthor: "{author}"\n---\n# Example\n')
        self.write(f"{self.CREATOR_ROOT}/NOTICE", f"Copyright 2026 {author} and contributors\n")

    def test_existing_handle_only_creator_does_not_require_a_display_name(self) -> None:
        self.write_creator(handle_only=True)
        base = self.commit("handle-only creator")
        self.write(f"{self.CREATOR_ROOT}/README.md", "# Updated documentation\n")
        self.commit("update docs")

        self.assertEqual(0, verifier.run(base, "HEAD"))

    def test_handle_only_correction_can_accompany_a_runtime_repair(self) -> None:
        self.write_creator()
        self.write(f"{self.CREATOR_ROOT}/go.mod", "module example\n")
        base = self.commit("original creator")
        self.write_creator(handle_only=True)
        self.write(f"{self.CREATOR_ROOT}/go.mod", "module example\nrequire example.org/dependency v1.0.0\n")
        self.commit("honor handle-only identity and repair dependency")

        self.assertEqual(0, verifier.run(base, "HEAD"))

    def test_new_cli_accepts_explicit_handle_only_creator(self) -> None:
        self.write("README.md", "# Library\n")
        base = self.commit("base")
        self.write_creator(handle_only=True)
        self.commit("new handle-only cli")

        self.assertEqual(0, verifier.run(base, "HEAD"))

    def test_creator_handle_change_with_runtime_change_is_rejected(self) -> None:
        self.write_creator()
        base = self.commit("original creator")
        manifest = self.creator_manifest()
        manifest["creator"] = {"handle": "different-creator", "name": "Original Creator"}
        self.write(f"{self.CREATOR_ROOT}/.printing-press.json", json.dumps(manifest))
        self.write(f"{self.CREATOR_ROOT}/main.go", "package main\n")
        self.commit("change canonical owner and runtime")

        self.assertEqual(1, verifier.run(base, "HEAD"))

    def test_handle_only_correction_does_not_allow_owner_transfer(self) -> None:
        self.write_creator()
        base = self.commit("original creator")
        self.write_creator(handle_only=True)
        manifest = self.creator_manifest(handle_only=True)
        manifest["owner"] = "different-creator"
        self.write(f"{self.CREATOR_ROOT}/.printing-press.json", json.dumps(manifest))
        self.write(f"{self.CREATOR_ROOT}/main.go", "package main\n")
        self.commit("attempt owner transfer with privacy correction")

        self.assertEqual(1, verifier.run(base, "HEAD"))

    def test_handle_only_correction_does_not_allow_an_unrelated_skill_author(self) -> None:
        self.write_creator()
        base = self.commit("original creator")
        self.write_creator(handle_only=True)
        self.write(f"{self.CREATOR_ROOT}/SKILL.md", '---\nauthor: "different-creator"\n---\n# Example\n')
        self.commit("change skill authorship")

        self.assertEqual(1, verifier.run(base, "HEAD"))

    def test_display_name_change_to_another_person_with_runtime_is_rejected(self) -> None:
        self.write_creator()
        base = self.commit("original creator")
        manifest = self.creator_manifest()
        manifest["creator"] = {"handle": "original-creator", "name": "Another Person"}
        manifest["printer_name"] = "Another Person"
        self.write(f"{self.CREATOR_ROOT}/.printing-press.json", json.dumps(manifest))
        self.write(f"{self.CREATOR_ROOT}/main.go", "package main\n")
        self.commit("attempt unrelated display-name change")

        self.assertEqual(1, verifier.run(base, "HEAD"))

    def test_handle_only_creator_does_not_exempt_a_generated_mirror_author_change(self) -> None:
        self.write_creator(handle_only=True)
        manifest = self.creator_manifest(handle_only=True)
        manifest["printer_name"] = "original-creator"
        self.write(f"{self.CREATOR_ROOT}/.printing-press.json", json.dumps(manifest))
        self.write("cli-skills/pp-example/SKILL.md", '---\nauthor: "original-creator"\n---\n')
        base = self.commit("handle-only creator and generated mirror")
        self.write("cli-skills/pp-example/SKILL.md", '---\nauthor: "unrelated-author"\n---\n')
        self.write(f"{self.CREATOR_ROOT}/main.go", "package main\n")
        self.commit("attempt mirror author change with runtime change")

        self.assertEqual(1, verifier.run(base, "HEAD"))

    def test_non_library_pr_ignores_unrelated_baseline_attribution_gaps(self) -> None:
        base = self.commit_base_with_stale_manifest()
        self.git("switch", "-c", "feature")
        self.write(".github/workflows/verify-library-conventions.yml", "name: Verify\n")
        self.git("add", ".")
        self.git("commit", "-m", "update workflow")

        self.assertEqual(0, verifier.run(base, "HEAD"))

    def test_touched_existing_cli_still_requires_attribution(self) -> None:
        base = self.commit_base_with_stale_manifest()
        self.git("switch", "-c", "feature")
        self.write("library/search/google-search-console/README.md", "# Updated\n")
        self.git("add", ".")
        self.git("commit", "-m", "update cli docs")

        self.assertEqual(1, verifier.run(base, "HEAD"))

    def test_new_cli_allows_printer_equal_to_owner(self) -> None:
        self.write("README.md", "# repo\n")
        self.git("add", ".")
        self.git("commit", "-m", "base")
        base = self.git("rev-parse", "HEAD").stdout.strip()

        self.git("switch", "-c", "feature")
        self.write_manifest(
            "library/other/openalex",
            owner="hiten-shah",
            printer="hiten-shah",
            printer_name="Hiten Shah",
        )
        self.write("library/other/openalex/README.md", "# OpenAlex\n")
        self.git("add", ".")
        self.git("commit", "-m", "add openalex")

        self.assertEqual(0, verifier.run(base, "HEAD"))


class SkillAuthorParsingTest(unittest.TestCase):
    PLAIN = '---\nname: pp-foo\nauthor: "Ada Lovelace"\n---\n\n# Foo\n'

    def test_plain_frontmatter_author(self) -> None:
        self.assertEqual("Ada Lovelace", verifier.skill_author(self.PLAIN))

    def test_leading_bom_does_not_hide_author(self) -> None:
        # A SKILL.md with a leading UTF-8 BOM must resolve to the same author as
        # the BOM-free file, so stripping the BOM is not read as an attribution flip.
        bom = "\ufeff" + self.PLAIN
        self.assertEqual("Ada Lovelace", verifier.skill_author(bom))
        self.assertEqual(verifier.skill_author(bom), verifier.skill_author(self.PLAIN))

    def test_leading_comment_does_not_hide_author(self) -> None:
        commented = "<!-- // PATCH: hand-edited headline -->\n" + self.PLAIN
        self.assertEqual("Ada Lovelace", verifier.skill_author(commented))
        self.assertEqual(verifier.skill_author(commented), verifier.skill_author(self.PLAIN))

    def test_bom_then_comment_does_not_hide_author(self) -> None:
        noisy = "\ufeff<!-- // PATCH: note -->\n" + self.PLAIN
        self.assertEqual("Ada Lovelace", verifier.skill_author(noisy))
        self.assertEqual(verifier.skill_author(noisy), verifier.skill_author(self.PLAIN))

    def test_multiple_leading_comments_do_not_hide_author(self) -> None:
        noisy = "<!-- generated header -->\n<!-- // PATCH: note -->\n" + self.PLAIN
        self.assertEqual("Ada Lovelace", verifier.skill_author(noisy))
        self.assertEqual(verifier.skill_author(noisy), verifier.skill_author(self.PLAIN))

    def test_no_frontmatter_still_returns_none(self) -> None:
        self.assertIsNone(verifier.skill_author("# Foo\n\nNo frontmatter here.\n"))

    def test_attribution_only_correction_on_bom_file_is_not_a_surface_change(self) -> None:
        # Same BOM on both sides, only the author value changes: normalize must
        # report no surface change so an attribution-only fix isn't gated.
        before = "\ufeff" + self.PLAIN
        after = "\ufeff" + self.PLAIN.replace("Ada Lovelace", "Grace Hopper")
        self.assertEqual(
            verifier.normalize_skill_author(before),
            verifier.normalize_skill_author(after),
        )

    def test_bom_removal_alone_is_not_a_surface_change(self) -> None:
        self.assertEqual(
            verifier.normalize_skill_author("\ufeff" + self.PLAIN),
            verifier.normalize_skill_author(self.PLAIN),
        )


if __name__ == "__main__":
    unittest.main()
