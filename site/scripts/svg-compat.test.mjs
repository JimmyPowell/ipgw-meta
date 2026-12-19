import assert from 'node:assert/strict';
import { findPackageJSON } from 'node:module';
import { test } from 'node:test';
import { optimize } from 'svgo';

test('Astro SVG optimization applies selector styles only to matching elements', () => {
  // Guard against accidentally testing a different copy of SVGO.
  const astroSvgo = findPackageJSON('svgo', import.meta.resolve('astro'));
  assert.equal(findPackageJSON('svgo', import.meta.url), astroSvgo);

  const { data } = optimize(`
    <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16">
      <style>.icon > [data-layer="dot"] { fill: teal }</style>
      <g class="icon">
        <rect data-layer="base" width="16" height="16" fill="gray"/>
        <circle data-layer="dot" cx="8" cy="8" r="4"/>
      </g>
    </svg>`, { plugins: ['inlineStyles', 'convertStyleToAttrs'] });

  assert.match(data, /<circle\b[^>]*\sfill="teal"/);
  assert.match(data, /<rect\b[^>]*\sfill="gray"/);
  assert.doesNotMatch(data, /<style\b/);
});
