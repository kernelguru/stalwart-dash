import { useState } from 'react';
import { LuKeyRound, LuLogIn, LuUser, LuLock } from 'react-icons/lu';
import { api } from '../api.js';

export default function Login({ onLogin }) {
  const [mode, setMode] = useState('password');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (e) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await api('/auth/login', {
        method: 'POST',
        body: mode === 'password' ? { username, password } : { apiKey },
      });
      await onLogin();
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="login-wrap">
      <div className="bg-orbs" aria-hidden="true"><span /><span /><span /></div>
      <form className="login glass" onSubmit={submit}>
        <div className="brand brand-lg">
          <img src="/favicon.svg" alt="" />
          <div>
            <strong>Stalwart Dash</strong>
            <small>Mit dem Stalwart-Admin-Konto anmelden</small>
          </div>
        </div>

        <div className="segmented" role="tablist">
          <button type="button" className={mode === 'password' ? 'active' : ''} onClick={() => setMode('password')}>
            <LuUser /> Passwort
          </button>
          <button type="button" className={mode === 'apikey' ? 'active' : ''} onClick={() => setMode('apikey')}>
            <LuKeyRound /> API-Schlüssel
          </button>
        </div>

        {mode === 'password' ? (
          <>
            <label className="field">
              <span>Benutzer</span>
              <div className="input"><LuUser /><input autoFocus autoComplete="username" value={username} onChange={(e) => setUsername(e.target.value)} placeholder="admin" /></div>
            </label>
            <label className="field">
              <span>Passwort</span>
              <div className="input"><LuLock /><input type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} /></div>
            </label>
          </>
        ) : (
          <label className="field">
            <span>API-Schlüssel</span>
            <div className="input"><LuKeyRound /><input autoFocus value={apiKey} onChange={(e) => setApiKey(e.target.value)} placeholder="API_…" /></div>
            <small className="hint">Für Konten mit Zwei-Faktor-Anmeldung. Anlegen im Stalwart Account Manager unter „Credentials“.</small>
          </label>
        )}

        {error && <div className="alert">{error}</div>}

        <button className="btn-primary" disabled={busy}>
          {busy ? <span className="spinner sm" /> : <LuLogIn />} Anmelden
        </button>
      </form>
    </div>
  );
}
