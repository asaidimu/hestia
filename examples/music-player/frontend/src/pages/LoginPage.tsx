import { useState } from "react";
import { Brand } from "../components/Brand";
import { messageOf } from "../lib/entity";
import { createBackend, type Backend } from "../services/hestia";

interface LoginPageProps {
  onSignedIn: (backend: Backend) => void;
  /** Set when the server could not be reached, or the session ended. */
  notice: string | null;
}

export function LoginPage({ onSignedIn, notice }: LoginPageProps) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit(event: React.SyntheticEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      onSignedIn(await createBackend({ email, password }));
    } catch (e) {
      setError(messageOf(e));
      setBusy(false);
    }
  }

  const message = error ?? notice;

  return (
    <main className="login">
      <div className="ambient" aria-hidden="true" />
      <form className="login-card stack" onSubmit={(event) => void submit(event)}>
        <Brand />
        <h1 className="login-title">Welcome back</h1>
        <p className="dim">Sign in to listen, upload and publish.</p>
        <label className="field">
          <span className="field-label">Email</span>
          <input
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            autoComplete="username"
            autoFocus
            required
          />
        </label>
        <label className="field">
          <span className="field-label">Password</span>
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="current-password"
            required
          />
        </label>
        {message && (
          <p className="error" role="alert">
            {message}
          </p>
        )}
        <button className="btn btn-primary btn-lg" type="submit" disabled={busy}>
          {busy ? "Signing in…" : "Sign in"}
        </button>
      </form>
    </main>
  );
}
