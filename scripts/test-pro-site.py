"""Check both states of the sales page without writing files or contacting Stripe."""
import os
import runpy
import unittest
from pathlib import Path
from unittest.mock import patch

site = runpy.run_path(str(Path(__file__).with_name("build-site.py")))
source = (site["SRC"] / "pro/index.html").read_text()


class ProSite(unittest.TestCase):
    def render(self, lang, one="", five=""):
        with patch.dict(os.environ, PRO_CHECKOUT_1=one, PRO_CHECKOUT_5=five):
            return site["render"](source, "pro/", lang, site["Table"]())

    def test_plans(self):
        one = "https://buy.stripe.com/ExampleOne"
        five = "https://buy.stripe.com/ExampleFive"
        for a, b in [(one, ""), (one, one), (one, "https://buy.stripe.com/test_abc")]:
            with self.assertRaisesRegex(SystemExit, "two distinct live Stripe"):
                self.render("en", a, b)
        for lang in site["LANGS"]:
            page = self.render(lang)
            self.assertIn("buy-soon", page)
            self.assertNotIn("buy.stripe.com", page)
            page = self.render(lang, one, five)
            ref = "zh-tw" if lang == "zh-Hant" else lang
            for link in (one, five):
                self.assertEqual(page.count(f'{link}?client_reference_id={ref}"'), 1)
            self.assertNotIn("buy-soon", page)


if __name__ == "__main__":
    unittest.main()
