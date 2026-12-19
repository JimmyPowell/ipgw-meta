const defaults = { speed: 25, sway: 55, follow: 60, radius: 350 };
export type MotionSettings = typeof defaults;
type Key = keyof MotionSettings;
export const maxRadius = 350;

function checkedKey(name: string): Key {
  if (!Object.prototype.hasOwnProperty.call(defaults, name)) {
    throw new TypeError('可用参数为 speed、sway、follow、radius');
  }
  return name as Key;
}

function limit(key: Key) {
  return key === 'radius' ? maxRadius : 100;
}

// Old preview links can supply an initial preset, never UI or pointer state.
function initialSettings() {
  const query = new URLSearchParams(location.search);
  const values = { ...defaults };
  if (query.has('motion')) {
    for (const key of Object.keys(defaults) as Key[]) {
      const value = query.get(key);
      if (value && /^\d{1,3}$/.test(value)) values[key] = Math.min(limit(key), Number(value));
    }
  }
  return values;
}

export function initMotion(hero: HTMLElement): Readonly<MotionSettings> {
  // The canvas holds this object for the whole page lifetime, including
  // theme changes and resizes. Only expose copies to the console.
  const values = initialSettings();
  const template = document.querySelector<HTMLTemplateElement>('#motion-template')!;
  const panel = template.content.querySelector<HTMLElement>('.motion-preview')!;
  const toggle = panel.querySelector<HTMLButtonElement>('#motion-toggle')!;
  const pin = panel.querySelector<HTMLButtonElement>('[name="pin"]')!;
  const sliders = panel.querySelectorAll<HTMLInputElement>('input[type="range"]');

  function render() {
    hero.style.setProperty('--pin-diameter', values.radius * 2 + 'px');
    for (const slider of sliders) {
      slider.valueAsNumber = values[checkedKey(slider.name)];
      const text = slider.value + slider.dataset.unit;
      slider.nextElementSibling!.textContent = text;
      slider.setAttribute('aria-valuetext', text);
    }
  }

  function set(changes: Partial<MotionSettings>) {
    if (!changes || typeof changes !== 'object' || Array.isArray(changes)) {
      throw new TypeError('请使用 ipgwMotion.set({ follow: 60 })');
    }
    const next = { ...values };
    for (const [name, value] of Object.entries(changes)) {
      const key = checkedKey(name);
      if (!Number.isInteger(value) || value < 0 || value > limit(key)) {
        throw new RangeError(`${key} 需要 0 到 ${limit(key)} 之间的整数`);
      }
      next[key] = value;
    }
    Object.assign(values, next);
    render();
    return { ...values };
  }

  function setPin(active: boolean) {
    pin.setAttribute('aria-pressed', String(active));
    hero.toggleAttribute('data-pinned', active);
  }

  function releasePreview() {
    setPin(false);
    hero.removeAttribute('data-preview-hover');
    hero.removeAttribute('data-preview-radius');
  }

  function debug(open = !panel.isConnected) {
    if (typeof open !== 'boolean') throw new TypeError('请使用 ipgwMotion.debug(true) 或 ipgwMotion.debug(false)');
    if (open) {
      if (!panel.isConnected) template.after(panel);
      toggle.setAttribute('aria-expanded', 'true');
    } else {
      releasePreview();
      panel.remove();
    }
    return open;
  }

  for (const slider of sliders) {
    slider.addEventListener('input', () => set({ [slider.name]: slider.valueAsNumber }));
    if (slider.name === 'speed') continue;
    const attribute = slider.name === 'radius' ? 'data-preview-radius' : 'data-preview-hover';
    const show = () => hero.toggleAttribute(attribute, true);
    const hide = () => hero.removeAttribute(attribute);
    slider.addEventListener('pointerdown', e => {
      slider.setPointerCapture(e.pointerId);
      show();
    });
    slider.addEventListener('lostpointercapture', hide);
    slider.addEventListener('keydown', e => {
      if (/^(Arrow|Page|Home|End)/.test(e.key)) show();
    });
    slider.addEventListener('keyup', hide);
    slider.addEventListener('blur', hide);
  }
  pin.addEventListener('click', () => setPin(!hero.hasAttribute('data-pinned')));
  toggle.addEventListener('click', () => {
    toggle.setAttribute('aria-expanded', String(toggle.getAttribute('aria-expanded') !== 'true'));
  });
  panel.addEventListener('keydown', e => {
    if (e.key === 'Escape') debug(false);
  });

  render();
  Object.assign(window, {
    ipgwMotion: {
      debug,
      get: (key?: Key) => key === undefined ? { ...values } : values[checkedKey(key)],
      set,
      reset() {
        releasePreview();
        return set(defaults);
      },
    },
  });
  return values;
}
