import { NavLink } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import {
  IconKey,
  IconModelCluster,
  IconSettings,
  IconSidebarDashboard,
  IconSidebarMonitor,
  IconSidebarProviders,
  IconSidebarUsage,
} from '@/components/ui/icons';
import { INLINE_LOGO_JPEG } from '@/assets/logoInline';
import { TenantRoutes } from '@/router/TenantRoutes';
import { useTenantAuthStore } from '@/stores';
import styles from './TenantLayout.module.scss';

export function TenantLayout() {
  const { t } = useTranslation();
  const tenant = useTenantAuthStore((state) => state.tenant);
  const logout = useTenantAuthStore((state) => state.logout);

  const navItems = [
    { path: '/', label: t('tenant_panel.nav_dashboard'), icon: <IconSidebarDashboard size={16} />, end: true },
    { path: '/ai-providers', label: t('tenant_panel.nav_providers'), icon: <IconSidebarProviders size={16} /> },
    { path: '/client-groups', label: t('tenant_panel.nav_groups'), icon: <IconModelCluster size={16} /> },
    { path: '/client-keys', label: t('tenant_panel.nav_keys'), icon: <IconKey size={16} /> },
    { path: '/monitoring', label: t('tenant_panel.nav_monitoring'), icon: <IconSidebarMonitor size={16} /> },
    { path: '/usage-analytics', label: t('tenant_panel.nav_usage'), icon: <IconSidebarUsage size={16} /> },
    { path: '/account', label: t('tenant_panel.nav_account'), icon: <IconSettings size={16} /> },
  ];

  return (
    <div className={styles.shell}>
      <aside className={styles.sidebar}>
        <div className={styles.brand}>
          <img src={INLINE_LOGO_JPEG} alt="CPA" />
          <span>{t('tenant_panel.brand_title')}</span>
        </div>
        <nav className={styles.nav} aria-label={t('tenant_panel.brand_title')}>
          {navItems.map((item) => (
            <NavLink
              key={item.path}
              to={item.path}
              end={item.end}
              className={({ isActive }) => (isActive ? styles.navActive : undefined)}
            >
              {item.icon}
              <span>{item.label}</span>
            </NavLink>
          ))}
        </nav>
        <div className={styles.account}>
          <div className={styles.accountMeta}>
            <strong>{tenant?.display_name || t('tenant_panel.brand_title')}</strong>
          </div>
          <Button variant="secondary" size="sm" onClick={() => void logout()}>
            {t('tenant_panel.logout')}
          </Button>
        </div>
      </aside>
      <main className={styles.content}>
        <TenantRoutes />
      </main>
    </div>
  );
}
