import { useTranslation } from 'react-i18next';
import { Button } from './Button';
import styles from './Pagination.module.scss';

export interface PaginationProps {
  page: number;
  totalPages: number;
  totalItems?: number;
  disabled?: boolean;
  size?: 'xs' | 'sm';
  className?: string;
  onPageChange: (page: number) => void;
}

export function Pagination({
  page,
  totalPages,
  totalItems,
  disabled = false,
  size = 'sm',
  className,
  onPageChange,
}: PaginationProps) {
  const { t } = useTranslation();
  const safeTotal = Math.max(1, totalPages);
  const safePage = Math.min(Math.max(1, page), safeTotal);

  return (
    <div className={`${styles.pagination} ${className ?? ''}`.trim()}>
      <Button
        variant="secondary"
        size={size}
        disabled={disabled || safePage <= 1}
        onClick={() => onPageChange(Math.max(1, safePage - 1))}
      >
        {t('common.page_prev')}
      </Button>
      <span className={styles.info}>
        {typeof totalItems === 'number'
          ? t('common.page_summary', { current: safePage, total: safeTotal, count: totalItems })
          : `${safePage} / ${safeTotal}`}
      </span>
      <Button
        variant="secondary"
        size={size}
        disabled={disabled || safePage >= safeTotal}
        onClick={() => onPageChange(Math.min(safeTotal, safePage + 1))}
      >
        {t('common.page_next')}
      </Button>
    </div>
  );
}
