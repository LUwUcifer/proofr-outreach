import type { ReactNode } from 'react';

type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger';
type ButtonSize = 'sm' | 'md';

export function Button({
                           variant = 'primary',
                           size = 'md',
                           disabled,
                           onClick,
                           type = 'button',
                           children,
                           className = '',
                       }: {
    variant?: ButtonVariant;
    size?: ButtonSize;
    disabled?: boolean;
    onClick?: () => void;
    type?: 'button' | 'submit';
    children: ReactNode;
    className?: string;
}) {
    const base =
        'inline-flex items-center justify-center gap-1.5 rounded font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50';
    const variants: Record<ButtonVariant, string> = {
        primary: 'bg-trello-blue text-white hover:bg-trello-blue-hover',
        secondary: 'bg-trello-bg text-trello-navy hover:bg-trello-bg-hover',
        ghost: 'bg-transparent text-trello-navy hover:bg-trello-bg',
        danger: 'bg-trello-red text-white hover:bg-red-600',
    };
    const sizes: Record<ButtonSize, string> = {
        sm: 'px-2.5 py-1 text-sm',
        md: 'px-3.5 py-1.5 text-sm',
    };
    return (
        <button
            type={type}
            onClick={onClick}
            disabled={disabled}
            className={`${base} ${variants[variant]} ${sizes[size]} ${className}`}
        >
            {children}
        </button>
    );
}

export function Spinner({ label = 'Loading…' }: { label?: string }) {
    return (
        <div className="flex items-center gap-2 text-sm text-trello-gray" role="status">
            <svg className="h-4 w-4 animate-spin" viewBox="0 0 24 24" fill="none" aria-hidden>
                <circle cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="3" opacity=".2" />
                <path d="M22 12a10 10 0 0 1-10 10" stroke="currentColor" strokeWidth="3" strokeLinecap="round" />
            </svg>
            {label}
        </div>
    );
}

export function Alert({
                          variant = 'error',
                          children,
                      }: {
    variant?: 'error' | 'info' | 'success';
    children: ReactNode;
}) {
    const cls = {
        error: 'border-trello-red/30 bg-trello-red/10 text-trello-red',
        info: 'border-trello-blue/30 bg-trello-blue/10 text-trello-blue',
        success: 'border-trello-green/30 bg-trello-green/10 text-trello-green-hover',
    }[variant];
    return <div className={`rounded border px-3 py-2 text-sm ${cls}`}>{children}</div>;
}

export function EmptyState({
                               title,
                               description,
                               action,
                           }: {
    title: string;
    description: string;
    action?: ReactNode;
}) {
    return (
        <div className="mx-auto max-w-md py-6 text-center">
            <h2 className="text-lg font-semibold text-trello-navy">{title}</h2>
            <p className="mt-1 text-sm text-trello-gray">{description}</p>
            {action && <div className="mt-4">{action}</div>}
        </div>
    );
}

export function HookChip({ kind, label }: { kind: string; label: string }) {
    const colors: Record<string, string> = {
        college: 'bg-trello-purple/10 text-trello-purple',
        employer: 'bg-trello-green/15 text-trello-green-hover',
        skills: 'bg-trello-blue/10 text-trello-blue',
        city: 'bg-trello-yellow/15 text-yellow-700',
        interest: 'bg-trello-red/10 text-trello-red',
        semantic: 'bg-trello-gray/10 text-trello-gray',
    };
    return (
        <span
            className={`inline-flex items-center rounded px-2 py-0.5 text-xs font-medium ${
                colors[kind] || colors.semantic
            }`}
        >
      {label}
    </span>
    );
}

export function ScoreBadge({ score }: { score: number }) {
    const pct = Math.round(score * 100);
    const color =
        pct >= 60
            ? 'bg-trello-green text-white'
            : pct >= 35
                ? 'bg-trello-yellow text-trello-navy'
                : 'bg-trello-bg-hover text-trello-gray';
    return (
        <span
            className={`inline-flex h-9 min-w-[3rem] items-center justify-center rounded font-bold text-sm ${color}`}
        >
      {pct}%
    </span>
    );
}