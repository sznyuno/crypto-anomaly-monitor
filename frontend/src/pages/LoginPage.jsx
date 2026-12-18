import React, { useState } from "react";

import { login } from "../api/client";

function LoginPage({ onLogin }) {
  const [username, setUsername] = useState("admin");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const submit = async (event) => {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      const data = await login(username, password);
      onLogin(data.access_token);
    } catch (err) {
      setError(err.message || "Не удалось войти");
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="login-page">
      <div className="login-layout">
        <section className="login-editorial">
          <p className="eyebrow">Наблюдение за крипторынком</p>
          <h1 className="login-display">Crypto Anomaly Monitor</h1>
          <p className="login-lead">
            Сервис отслеживает резкие изменения цены, объема и волатильности на крипторынке и помогает быстро замечать события, которые требуют внимания.
          </p>
          <div className="login-rule" />
          <p className="login-meta">UTC-лента / Шаг 1м / Мониторинг рынка</p>
        </section>

        <form className="card login-card login-form-panel" onSubmit={submit}>
          <p className="eyebrow">Доступ к мониторингу</p>
          <h2>Вход</h2>
          <label>
            Логин
            <input autoComplete="username" required value={username} onChange={(e) => setUsername(e.target.value)} />
          </label>
          <label>
            Пароль
            <input type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} />
          </label>
          {error && <p className="error">{error}</p>}
          <button disabled={loading}>{loading ? "Вход..." : "Войти"}</button>
        </form>
      </div>
    </div>
  );
}

export default LoginPage;
