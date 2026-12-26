import unittest

from check_comments import KINDS, scan


class CommentTests(unittest.TestCase):
    def check(self, suffix, text, lines):
        self.assertEqual(sorted(scan(text, KINDS[suffix], suffix)), lines)

    def test_go(self):
        self.check(".go", '//go:embed dist\nvar url = `https://lab` // note\n/* a\nb */', [2, 3])

    def test_vue(self):
        self.check(".vue", """<template><!-- note --></template>
<script>const url = "https://lab" // note
</script>
<style>#app { color: #fff } /* note */</style>""", [1, 2, 4])

    def test_hash(self):
        self.check(".sh", '#!/bin/sh\necho "#ok" # note', [2])
        self.check(".py", 's = "#" # note', [1])
        self.check(".yaml", 'url: https://lab/#ok\n# note', [2])

    def test_sql(self):
        self.check(".sql", "SELECT '--'; -- note", [1])

    def test_deploy(self):
        self.check(".conf", "proxy_buffering off; # note", [1])
        self.check(".service", "[Unit]\n; note\n  # note", [2, 3])


if __name__ == "__main__":
    unittest.main()
