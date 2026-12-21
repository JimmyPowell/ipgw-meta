import { useEffect, useId, useRef, useState } from "react";

// Red and green encode displacement along the inward normal of a capsule.
// Only the rim bends. The texture contains no pixels from the page.
function displacementMap(width: number, height: number) {
  const canvas = document.createElement("canvas");
  canvas.width = width * 2;
  canvas.height = height * 2;
  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  const image = ctx.createImageData(canvas.width, canvas.height);
  const radius = height / 2;
  for (let j = 0; j < canvas.height; j++) {
    const y = (j + 0.5) / 2 - radius;
    for (let i = 0; i < canvas.width; i++) {
      const x = (i + 0.5) / 2;
      const dx = x - Math.max(radius, Math.min(width - radius, x));
      const distance = Math.hypot(dx, y);
      // Model a circular bevel on the outer 40% of the radius. Snell's
      // law for air to glass (n = 1.5) gives the ray angle inside it.
      const sine = Math.min(1, Math.max(0, (distance / radius - 0.6) / 0.4));
      const bend = Math.asin(sine) - Math.asin(sine / 1.5);
      const amount = 110 * Math.tan(bend) / (distance || 1);
      const p = 4 * (j * canvas.width + i);
      image.data[p] = 128 - dx * amount;
      image.data[p + 1] = 128 - y * amount;
      image.data[p + 3] = 255;
    }
  }
  ctx.putImageData(image, 0, 0);
  return canvas.toDataURL();
}

// Each lens has its own map. Translation and scale don't resize its layout
// box, so the moving lens reuses the same texture for the whole gesture.
export function DockRefraction({ depth = 0.8 }: { depth?: number }) {
  const id = useId();
  const edge = useRef<HTMLDivElement>(null);
  const [map, setMap] = useState<{ width: number; height: number; href: string }>();

  useEffect(() => {
    const node = edge.current;
    if (!node || !window.ResizeObserver || !CSS.supports("backdrop-filter", "url(#lens)")) return;
    const observer = new ResizeObserver(() => {
      const { offsetWidth: width, offsetHeight: height } = node;
      if (!width || !height) return;
      try {
        const href = displacementMap(width, height);
        if (href) setMap({ width, height, href });
      } catch {
        // Canvas readback can be restricted by privacy settings.
        observer.disconnect();
        setMap(undefined);
      }
    });
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  return (
    <>
      {map && (
        <svg width="0" height="0" className="absolute" aria-hidden="true">
          <filter id={id} filterUnits="userSpaceOnUse" x="0" y="0" width={map.width} height={map.height}
            colorInterpolationFilters="sRGB">
            <feImage width={map.width} height={map.height} href={map.href} result="field" />
            <feDisplacementMap in="SourceGraphic" in2="field" xChannelSelector="R" yChannelSelector="G"
              scale={map.height * depth} />
          </filter>
        </svg>
      )}
      <div ref={edge} aria-hidden="true" className="dock-refraction"
        style={{ backdropFilter: map ? `url(#${id})` : undefined }} />
    </>
  );
}
