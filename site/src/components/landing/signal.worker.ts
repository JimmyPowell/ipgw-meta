import { populate, type Geometry } from './signalField';

let logo: ImageData;

self.onmessage = ({ data }: MessageEvent<{ geometry: Geometry; image?: ImageData }>) => {
  logo ??= data.image!;
  const field = populate(logo, data.geometry);
  self.postMessage(field, { transfer: [field.values.buffer] });
};
