import {test, expect} from "@playwright/test";

test.use({hasTouch:true, viewport:{width:400,height:844}});
for (const path of ["/#install", "/getting-started/cli/", "/faq/", "/changelog/"]) {
  for (const taps of [1,2]) {
    test("the mobile menu honors " + taps + " early taps on " + path, async ({page,baseURL})=>{
      let release;
      const waiting = new Promise(resolve=>{ release=resolve; });
      await page.route("**/*", async route=>{
        if (new URL(route.request().url()).origin !== baseURL) return route.abort();
        if (route.request().resourceType()==="script") await waiting;
        await route.continue();
      });
      const menu=page.locator("#menu");
      const state=String(taps===1);
      try {
        await page.goto(path,{waitUntil:"commit"});
        await expect(menu).toBeVisible();
        for(let i=0;i<taps;i++) await menu.tap();
        await expect(menu).toHaveAttribute("aria-expanded",state);
      } finally {release();}
      await page.waitForLoadState("load");
      await expect(menu).toHaveAttribute("aria-expanded",state);
      if(taps===2) await menu.tap();
      for (const label of ["常见问题","更新日志"]) {
        await expect(page.locator("#home-links").getByRole("link",{name:label,exact:true})).toBeVisible();
      }
      await page.keyboard.press("Escape");
      await expect(menu).toHaveAttribute("aria-expanded","false");
      await menu.tap();
      await expect(menu).toHaveAttribute("aria-expanded","true");
      await page.setViewportSize({width:1100,height:800});
      await expect(menu).toHaveAttribute("aria-expanded","false");
    });
  }
}
