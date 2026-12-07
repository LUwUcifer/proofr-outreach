export interface Hook {
    kind: string;
    label: string;
    weight: number;
    user_fact: string;
    founder_fact: string;
}

export interface Project {
    name: string;
    description: string;
    tech?: string[];
}

export interface ProfileFacts {
    name: string;
    college: string;
    degree: string;
    grad_year?: number;
    city?: string;
    skills: string[];
    companies: string[];
    projects: Project[];
    positions: string[];
    interests: string[];
    achievements: string[];
}

export interface Profile {
    id: string;
    facts: ProfileFacts;
    confirmed_at: string | null;
    created_at: string;
    updated_at: string;
    parse_warnings?: string[];
}

export interface Startup {
    id: number;
    name: string;
    domain: string;
    sector: string;
    stage: string;
    city: string;
    one_liner: string;
    why_picked: string;
    tech_stack: string[];
    founded_year?: number;
    team_size: string;
    careers_url: string;
    source_url: string;
}

export interface Experience {
    company: string;
    role: string;
    years: string;
}

export interface Founder {
    id: number;
    startup_id: number;
    name: string;
    role: string;
    college: string;
    past_companies: string[];
    experience: Experience[];
    city: string;
    interests: string[];
    bio: string;
    profile_url: string;
    email: string;
    email_status: string;
    email_confidence: number;
    email_checked_at: string | null;
    source_urls: Record<string, string>;
}

export interface FounderDetail extends Founder {
    startup: Startup;
}

export interface Match {
    id: string;
    profile_id: string;
    rank: number;
    score: number;
    rule_score: number;
    embed_score: number;
    hooks: Hook[];
    reason: string;
    founder: Founder;
    startup: Startup;
    draft_id?: string;
}

export interface ValidatorIssue {
    severity: 'error' | 'warning';
    claim: string;
    message: string;
}

export interface ValidatorReport {
    ok: boolean;
    issues?: ValidatorIssue[];
}

export interface Draft {
    id: string;
    match_id: string;
    subject: string;
    body: string;
    edited_body: string;
    generator: 'template' | 'llm';
    fallback_reason?: string | null;
    validator_report: ValidatorReport;
    outreach_id?: string;
    created_at: string;
    updated_at: string;
}

export interface OutreachItem {
    id: string;
    draft_id: string;
    match_id: string;
    status: 'drafted' | 'test_sent' | 'replied' | 'follow_up' | 'closed';
    notes: string;
    founder_name: string;
    startup_name: string;
    subject: string;
    updated_at: string;
}

export interface OutreachEvent {
    id: number;
    status: string;
    note: string;
    created_at: string;
}

export interface Draft {
    id: string;
    match_id: string;
    profile_id: string;
    subject: string;
    body: string;
    edited_body: string;
    generator: 'template' | 'llm';
    fallback_reason?: string | null;
    validator_report: ValidatorReport;
    featured_project_index: number;
    outreach_id?: string;
    created_at: string;
    updated_at: string;
}

export interface OutreachDetail extends OutreachItem {
    events: OutreachEvent[];
}

export interface TestSendResult {
    sent_to: string;
    mailpit_url?: string | null;
    outreach: OutreachDetail;
}