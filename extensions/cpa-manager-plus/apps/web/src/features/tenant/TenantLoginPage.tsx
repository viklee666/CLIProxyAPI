import { useEffect, useState } from 'react';
import { Navigate, useLocation, useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { Input } from '@/components/ui/Input';
import { SelectionCheckbox } from '@/components/ui/SelectionCheckbox';
import { IconEye, IconEyeOff, IconMoon, IconSun } from '@/components/ui/icons';
import { INLINE_LOGO_JPEG } from '@/assets/logoInline';
import { useTenantAuthStore, useThemeStore } from '@/stores';
import { detectApiBaseFromLocation } from '@/utils/connection';
import styles from '@/features/login/LoginPage.module.scss';

type RedirectState = { from?: { pathname?: string } };

export function TenantLoginPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const isAuthenticated = useTenantAuthStore((state) => state.isAuthenticated);
  const login = useTenantAuthStore((state) => state.login);
  const restoreSession = useTenantAuthStore((state) => state.restoreSession);
  const remembered = useTenantAuthStore((state) => state.rememberSession);
  const theme = useThemeStore((state) => state.theme);
  const cycleTheme = useThemeStore((state) => state.cycleTheme);
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [rememberSession, setRememberSession] = useState(remembered);
  const [loading, setLoading] = useState(false);
  const [restoring, setRestoring] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    void restoreSession()
      .then((restored) => {
        if (active && restored) {
          const target = (location.state as RedirectState | null)?.from?.pathname || '/';
          navigate(target, { replace: true });
        }
      })
      .finally(() => {
        if (active) setRestoring(false);
      });
    return () => {
      active = false;
    };
  }, [location.state, navigate, restoreSession]);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!password.trim() || loading) return;
    setLoading(true);
    setError('');
    try {
      await login({
        apiBase: detectApiBaseFromLocation(),
        password,
        rememberSession,
      });
      const target = (location.state as RedirectState | null)?.from?.pathname || '/';
      navigate(target, { replace: true });
    } catch (loginError) {
      setError(loginError instanceof Error ? loginError.message : t('notification.login_failed'));
    } finally {
      setLoading(false);
    }
  };

  if (isAuthenticated && !restoring) {
    const target = (location.state as RedirectState | null)?.from?.pathname || '/';
    return <Navigate to={target} replace />;
  }

  return (
    <main className={styles.container}>
      <div className={styles.toolBar}>
        <button
          type="button"
          className={styles.toolButton}
          onClick={cycleTheme}
          aria-label={t('theme.switch')}
          title={t('theme.switch')}
        >
          {theme === 'dark' ? <IconMoon size={17} /> : <IconSun size={17} />}
        </button>
      </div>
      <div className={styles.formPanel}>
        <div className={styles.formContent}>
          <section className={styles.loginCard} aria-busy={restoring}>
            <div className={styles.cardBranding}>
              <img src={INLINE_LOGO_JPEG} alt="CPA" className={styles.logo} />
              <h1>{t('tenant_panel.login_title')}</h1>
              <p>{t('tenant_panel.login_subtitle')}</p>
            </div>
            {!restoring ? (
              <form className={styles.loginForm} onSubmit={submit}>
                <Input
                  label={t('tenant_panel.password_label')}
                  type={showPassword ? 'text' : 'password'}
                  value={password}
                  autoComplete="current-password"
                  autoFocus
                  onChange={(event) => setPassword(event.target.value)}
                  disabled={loading}
                  rightElement={
                    <button
                      type="button"
                      className="btn btn-ghost btn-xs btn-icon-only"
                      onClick={() => setShowPassword((prev) => !prev)}
                      aria-label={showPassword ? t('login.hide_key') : t('login.show_key')}
                      title={showPassword ? t('login.hide_key') : t('login.show_key')}
                    >
                      {showPassword ? <IconEyeOff size={16} /> : <IconEye size={16} />}
                    </button>
                  }
                />
                <SelectionCheckbox
                  checked={rememberSession}
                  onChange={setRememberSession}
                  ariaLabel={t('tenant_panel.remember_me')}
                  label={t('tenant_panel.remember_me')}
                  labelClassName={styles.toggleLabel}
                />
                {error ? <div className={styles.errorBox}>{error}</div> : null}
                <Button type="submit" loading={loading} fullWidth>
                  {t('tenant_panel.login_button')}
                </Button>
              </form>
            ) : (
              <div className={styles.splashContent}>
                <div className={styles.splashLoader}>
                  <div className={styles.splashLoaderBar} />
                </div>
              </div>
            )}
          </section>
        </div>
      </div>
    </main>
  );
}
