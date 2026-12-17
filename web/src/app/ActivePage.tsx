import { type AppView } from "./useApplication";
import { OverviewPage } from "../pages/OverviewPage";

import { deferred } from "./deferred";

const ProfilesPage = deferred(() => import("../pages/ProfilesPage").then((m) => m.ProfilesPage));
const SessionsPage = deferred(() => import("../pages/SessionsPage").then((m) => m.SessionsPage));
const AccountPage = deferred(() => import("../pages/AccountPage").then((m) => m.AccountPage));
const NetworkPage = deferred(() => import("../pages/NetworkPage").then((m) => m.NetworkPage));
const ReconnectPage = deferred(() => import("../pages/ReconnectPage").then((m) => m.ReconnectPage));
const LogsPage = deferred(() => import("../pages/LogsPage").then((m) => m.LogsPage));
const SettingsPage = deferred(() => import("../pages/SettingsPage").then((m) => m.SettingsPage));
const AboutPage = deferred(() => import("../pages/AboutPage").then((m) => m.AboutPage));

export function ActivePage({ app }: { app: AppView }) {
  switch (app.tab) {
    case "overview":
      return <OverviewPage app={app} />;
    case "profiles":
      return app.profileLoad === "ready" ? <ProfilesPage app={app} /> : null;
    case "sessions":
      return <SessionsPage app={app} />;
    case "account":
      return <AccountPage app={app} />;
    case "network":
      return <NetworkPage app={app} />;
    case "reconnect":
      return <ReconnectPage app={app} />;
    case "logs":
      return <LogsPage app={app} />;
    case "settings":
      return <SettingsPage app={app} />;
    case "about":
      return <AboutPage app={app} />;
  }
}
