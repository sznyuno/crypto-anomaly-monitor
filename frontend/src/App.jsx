import React, { useEffect, useMemo, useState } from "react";

import { AUTH_EXPIRED_EVENT } from "./api/client";
import { botStartUrl } from "./utils/telegram";
import DashboardPage from "./pages/DashboardPage";
import HistoryPage from "./pages/HistoryPage";
import LoginPage from "./pages/LoginPage";
import MethodologyPage from "./pages/MethodologyPage";
import SettingsPage from "./pages/SettingsPage";
import WalletPage from "./pages/WalletPage";

const BASE_TABS = [
  { id: "dashboard", label: "Панель" },
  { id: "history", label: "История" },
  { id: "methodology", label: "Методика" },
  { id: "settings", label: "Настройки" },
];
const TIMEZONE_STORAGE_KEY = "ui_timezone_mode";

function getInitialTimezoneMode() {
  const saved = localStorage.getItem(TIMEZONE_STORAGE_KEY);
  return saved === "local" ? "local" : "utc";
}

function App() {
  const [token, setToken] = useState(localStorage.getItem("auth_token") || "");
  const [activeTab, setActiveTab] = useState("dashboard");
  const [timezoneMode, setTimezoneMode] = useState(getInitialTimezoneMode);
  const [selectedWallet, setSelectedWallet] = useState(null);

  const isAuthorized = useMemo(() => Boolean(token), [token]);
  const tabs = useMemo(
    () => (selectedWallet ? [...BASE_TABS, { id: "wallet", label: "Кошелек" }] : BASE_TABS),
    [selectedWallet],
  );

  const onLogin = (newToken) => {
    localStorage.setItem("auth_token", newToken);
    setToken(newToken);
  };

  const onLogout = () => {
    localStorage.removeItem("auth_token");
    setToken("");
  };

  const onTimezoneChange = (event) => {
    const value = event.target.value === "local" ? "local" : "utc";
    setTimezoneMode(value);
    localStorage.setItem(TIMEZONE_STORAGE_KEY, value);
  };

  const openWalletProfile = (wallet) => {
    setSelectedWallet(wallet);
    setActiveTab("wallet");
  };

  useEffect(() => {
    const onAuthExpired = () => {
      setToken("");
    };
    window.addEventListener(AUTH_EXPIRED_EVENT, onAuthExpired);
    return () => window.removeEventListener(AUTH_EXPIRED_EVENT, onAuthExpired);
  }, []);

  if (!isAuthorized) {
    return <LoginPage onLogin={onLogin} />;
  }

  return (
    <div className="app-shell">
      <a className="skip-link" href="#main-content">
        К основному содержимому
      </a>
      <header className="topbar">
        <h1>CRYPTO ANOMALY MONITOR</h1>
        <div className="topbar-controls">
          <label className="timezone-control" htmlFor="timezone-mode">
            <span>Время</span>
            <select id="timezone-mode" value={timezoneMode} onChange={onTimezoneChange}>
              <option value="utc">UTC</option>
              <option value="local">Локальное</option>
            </select>
          </label>
          {tabs.map((tab) => (
            <button
              key={tab.id}
              className={activeTab === tab.id ? "nav-button active" : "nav-button"}
              onClick={() => setActiveTab(tab.id)}
            >
              {tab.label}
            </button>
          ))}
          {botStartUrl && (
            <a className="nav-button" href={botStartUrl} target="_blank" rel="noreferrer">
              Открыть бота
            </a>
          )}
          <button className="logout-button" onClick={onLogout}>
            Выйти
          </button>
        </div>
      </header>

      <main id="main-content" className="content">
        {activeTab === "dashboard" && (
          <DashboardPage token={token} timezoneMode={timezoneMode} onOpenWallet={openWalletProfile} />
        )}
        {activeTab === "history" && (
          <HistoryPage token={token} timezoneMode={timezoneMode} onOpenWallet={openWalletProfile} />
        )}
        {activeTab === "methodology" && <MethodologyPage />}
        {activeTab === "wallet" && (
          <WalletPage
            token={token}
            timezoneMode={timezoneMode}
            wallet={selectedWallet}
            onOpenWallet={openWalletProfile}
          />
        )}
        {activeTab === "settings" && <SettingsPage token={token} />}
      </main>
    </div>
  );
}

export default App;
