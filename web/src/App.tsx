import { useApplication } from "./app/useApplication";
import { AuthGate } from "./app/AuthGate";
import { CompactWindow } from "./app/CompactWindow";
import { AppShell } from "./app/AppShell";

export default function App() {
  const model = useApplication();
  const { auth } = model;
  if (!auth || (auth.auth_required && !auth.authenticated)) return <AuthGate app={model} />;
  const app = { ...model, auth };
  return app.isTrayRoute || app.isMainMiniMode ? <CompactWindow app={app} /> : <AppShell app={app} />;
}
