import type { ReactNode } from 'react';

/* ---------- Button ---------- */

type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger';
type ButtonSize = 'sm' | 'md' | 'lg';

export function Button({
                           variant = 'primary',
                           size = 'md',
                           disabled,
                           onClick,
                           type = 'button',
                           children,
                           className = '',
                           fullWidth,
                       }: {
    variant?: ButtonVariant;
    size?: ButtonSize;
    disabled?: boolean;
    onClick?: () => void;
    type?: 'button' | 'submit';
    children: ReactNode;
    className?: string;
    fullWidth?: boolean;
}) {
    const base =
        'focus-ring inline-flex items-center justify-center gap-1.5 rounded-lg font-medium ' +
        'transition-all duration-150 ease-smooth ' +
        'active:translate-y-[1px] disabled:cursor-not-allowed disabled:opacity-50 disabled:active:translate-y-0';
    const variants: Record<ButtonVariant, string> = {
        primary:
            'bg-brand-600 text-white shadow-sm hover:bg-brand-700 hover:shadow-brand-glow',
        secondary:
            'bg-white text-ink-900 border border-ink-200 shadow-xs hover:bg-ink-50 hover:border-ink-300',
        ghost:
            'bg-transparent text-ink-700 hover:bg-ink-100',
        danger:
            'bg-danger-600 text-white shadow-sm hover:bg-danger-700',
    };
    const sizes: Record<ButtonSize, string> = {
        sm: 'px-2.5 py-1.5 text-[13px]',
        md: 'px-4 py-2 text-sm',
        lg: 'px-5 py-2.5 text-[15px]',
    };
    return (
        <button
            type={type}
            onClick={onClick}
            disabled={disabled}
            className={`${base} ${variants[variant]} ${sizes[size]} ${fullWidth ? 'w-full' : ''} ${className}`}
        >
            {children}
        </button>
    );
}

/* ---------- Spinner ---------- */

export function Spinner({ label, size = 'sm' }: { label?: string; size?: 'sm' | 'md' }) {
    const dim = size === 'sm' ? 'h-4 w-4' : 'h-5 w-5';
    return (
        <span className="inline-flex items-center gap-2 text-sm text-ink-500" role="status">
      <svg className={`${dim} animate-spin`} viewBox="0 0 24 24" fill="none" aria-hidden>
        <circle cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="3" opacity=".15" />
        <path d="M22 12a10 10 0 0 1-10 10" stroke="currentColor" strokeWidth="3" strokeLinecap="round" />
      </svg>
            {label}
    </span>
    );
}

/* ---------- Alert ---------- */

type AlertVariant = 'error' | 'info' | 'success' | 'warning';

export function Alert({
                          variant = 'error',
                          children,
                      }: {
    variant?: AlertVariant;
    children: ReactNode;
}) {
    const styles: Record<AlertVariant, { box: string; icon: string }> = {
        error: { box: 'border-danger-200 bg-danger-50 text-danger-700', icon: '⚠' },
        info: { box: 'border-brand-200 bg-brand-50 text-brand-800', icon: 'ⓘ' },
        success: { box: 'border-success-200 bg-success-50 text-success-700', icon: '✓' },
        warning: { box: 'border-warn-200 bg-warn-50 text-warn-700', icon: '⚠' },
    };
    const s = styles[variant];
    return (
        <div
            className={`animate-fade-in-up flex gap-2.5 rounded-lg border px-3.5 py-2.5 text-sm ${s.box}`}
            role={variant === 'error' ? 'alert' : undefined}
        >
      <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-xs font-bold" aria-hidden>
        {s.icon}
      </span>
            <div className="min-w-0 flex-1">{children}</div>
        </div>
    );
}

/* ---------- Card ---------- */

export function Card({
                         children,
                         className = '',
                         interactive = false,
                     }: {
    children: ReactNode;
    className?: string;
    interactive?: boolean;
}) {
    return (
        <div
            className={`rounded-xl border border-ink-200 bg-white shadow-xs ${
                interactive
                    ? 'transition-all duration-200 ease-smooth hover:-translate-y-0.5 hover:border-ink-300 hover:shadow-md'
                    : ''
            } ${className}`}
        >
            {children}
        </div>
    );
}

/* ---------- Field wrapper ---------- */

export function Field({
                          label,
                          hint,
                          error,
                          required,
                          children,
                      }: {
    label: string;
    hint?: string;
    error?: string;
    required?: boolean;
    children: ReactNode;
}) {
    return (
        <label className="block">
      <span className="mb-1.5 flex items-baseline justify-between">
        <span className="text-[13px] font-medium text-ink-700">
          {label}
            {required && <span className="ml-0.5 text-danger-500">*</span>}
        </span>
          {hint && <span className="text-[11px] text-ink-400">{hint}</span>}
      </span>
            {children}
            {error && <span className="mt-1 block text-[12px] text-danger-600">{error}</span>}
        </label>
    );
}

/* ---------- Input / Textarea / Select ---------- */

const inputCls =
    'block w-full rounded-lg border border-ink-200 bg-white px-3 py-2 text-sm text-ink-900 ' +
    'placeholder:text-ink-400 shadow-xs transition-all duration-150 ' +
    'hover:border-ink-300 focus:border-brand-500 focus:outline-none focus:ring-2 focus:ring-brand-500/20 ' +
    'disabled:bg-ink-50 disabled:text-ink-500';

export function Input({
                          value, onChange, placeholder, type = 'text', required, disabled, maxLength,
                      }: {
    value: string;
    onChange: (v: string) => void;
    placeholder?: string;
    type?: string;
    required?: boolean;
    disabled?: boolean;
    maxLength?: number;
}) {
    return (
        <input
            type={type}
            value={value}
            onChange={e => onChange(e.target.value)}
            placeholder={placeholder}
            required={required}
            disabled={disabled}
            maxLength={maxLength}
            className={inputCls}
        />
    );
}

export function Textarea({
                             value, onChange, rows = 4, placeholder, maxLength, disabled,
                         }: {
    value: string;
    onChange: (v: string) => void;
    rows?: number;
    placeholder?: string;
    maxLength?: number;
    disabled?: boolean;
}) {
    return (
        <textarea
            value={value}
            onChange={e => onChange(e.target.value)}
            rows={rows}
            placeholder={placeholder}
            maxLength={maxLength}
            disabled={disabled}
            className={`${inputCls} resize-y font-mono text-[13px] leading-relaxed`}
        />
    );
}

export function Select({
                           value, onChange, disabled, children,
                       }: {
    value: number | string;
    onChange: (v: string) => void;
    disabled?: boolean;
    children: ReactNode;
}) {
    return (
        <select
            value={value}
            onChange={e => onChange(e.target.value)}
            disabled={disabled}
            className={`${inputCls} cursor-pointer disabled:cursor-not-allowed`}
        >
            {children}
        </select>
    );
}

/* ---------- Badge ---------- */

type BadgeTone = 'neutral' | 'brand' | 'success' | 'warn' | 'danger' | 'purple';

export function Badge({ tone = 'neutral', children }: { tone?: BadgeTone; children: ReactNode }) {
    const tones: Record<BadgeTone, string> = {
        neutral: 'bg-ink-100 text-ink-700 border-ink-200',
        brand: 'bg-brand-50 text-brand-700 border-brand-200',
        success: 'bg-success-50 text-success-700 border-success-200',
        warn: 'bg-warn-50 text-warn-700 border-warn-200',
        danger: 'bg-danger-50 text-danger-700 border-danger-200',
        purple: 'bg-purple-50 text-purple-700 border-purple-200',
    };
    return (
        <span className={`inline-flex items-center rounded-md border px-2 py-0.5 text-[11px] font-medium ${tones[tone]}`}>
      {children}
    </span>
    );
}

/* ---------- EmptyState ---------- */

export function EmptyState({
                               title, description, action, icon,
                           }: {
    title: string;
    description: string;
    action?: ReactNode;
    icon?: ReactNode;
}) {
    return (
        <div className="animate-fade-in-scale mx-auto max-w-md py-10 text-center">
            {icon && (
                <div className="mx-auto mb-4 flex h-14 w-14 items-center justify-center rounded-2xl bg-ink-100 text-ink-500">
                    {icon}
                </div>
            )}
            <h2 className="text-lg font-semibold text-ink-900">{title}</h2>
            <p className="mt-1.5 text-sm leading-relaxed text-ink-500">{description}</p>
            {action && <div className="mt-5">{action}</div>}
        </div>
    );
}

/* ---------- Skeleton ---------- */

export function Skeleton({ className = 'h-4 w-full' }: { className?: string }) {
    return <div className={`skeleton ${className}`} aria-hidden />;
}

/* ---------- ScoreBadge ---------- */

export function ScoreBadge({ score }: { score: number }) {
    const pct = Math.round(score * 100);
    const styles =
        pct >= 60
            ? 'bg-success-50 text-success-700 ring-success-500/20'
            : pct >= 35
                ? 'bg-warn-50 text-warn-700 ring-warn-500/20'
                : 'bg-ink-100 text-ink-600 ring-ink-500/10';
    return (
        <div className={`flex h-14 w-14 flex-col items-center justify-center rounded-xl ring-1 ${styles}`}>
            <span className="text-base font-bold leading-none tabular-nums">{pct}</span>
            <span className="mt-0.5 text-[10px] font-medium uppercase tracking-wider opacity-70">score</span>
        </div>
    );
}

/* ---------- HookChip ---------- */

export function HookChip({ kind, label }: { kind: string; label: string }) {
    const colors: Record<string, BadgeTone> = {
        college: 'purple',
        employer: 'success',
        skills: 'brand',
        city: 'warn',
        interest: 'danger',
        semantic: 'neutral',
    };
    const icons: Record<string, string> = {
        college: '🎓',
        employer: '💼',
        skills: '⚙',
        city: '📍',
        interest: '✦',
        semantic: '~',
    };
    return (
        <span
            className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-medium animate-fade-in ${
                {
                    purple: 'bg-purple-50 text-purple-700 border-purple-200',
                    success: 'bg-success-50 text-success-700 border-success-200',
                    brand: 'bg-brand-50 text-brand-700 border-brand-200',
                    warn: 'bg-warn-50 text-warn-700 border-warn-200',
                    danger: 'bg-danger-50 text-danger-700 border-danger-200',
                    neutral: 'bg-ink-100 text-ink-700 border-ink-200',
                }[colors[kind] || 'neutral']
            }`}
        >
      <span aria-hidden>{icons[kind] || '·'}</span>
            {label}
    </span>
    );
}