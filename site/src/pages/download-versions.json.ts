import versions from '../download-versions.json';

// The next build reads the exact version selection from the deployed site.
export function GET() {
  return Response.json(versions);
}
