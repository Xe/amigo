-- IDs are text because demo fixtures also use readable keys.
CREATE TABLE users (
    id text PRIMARY KEY,
    locale text NOT NULL,
    theme text NOT NULL,
    zone text NOT NULL,
    last_group_id text NOT NULL
);
CREATE TABLE profiles (
    id text PRIMARY KEY,
    user_id text NOT NULL UNIQUE REFERENCES users,
    name text NOT NULL
);
CREATE TABLE identities (
    phone text PRIMARY KEY,
    user_id text NOT NULL UNIQUE REFERENCES users
);
CREATE TABLE sessions (
    id text PRIMARY KEY,
    data text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_expiry ON sessions (expires_at);
CREATE TABLE session_refs (
    digest text PRIMARY KEY,
    user_id text NOT NULL REFERENCES users,
    expires_at timestamptz NOT NULL
);
CREATE INDEX session_refs_user ON session_refs (user_id);
CREATE INDEX session_refs_expiry ON session_refs (expires_at);

CREATE TABLE groups (
    id text PRIMARY KEY,
    name text NOT NULL
);
CREATE TABLE group_members (
    group_id text REFERENCES groups,
    profile_id text REFERENCES profiles,
    role text NOT NULL,
    status text NOT NULL,
    PRIMARY KEY (group_id, profile_id)
);
CREATE INDEX membership_by_profile ON group_members (profile_id, status);
CREATE TABLE invitations (
    id text PRIMARY KEY,
    group_id text NOT NULL REFERENCES groups,
    digest text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    reusable boolean NOT NULL,
    revoked boolean NOT NULL
);
CREATE TABLE events (
    id text PRIMARY KEY,
    group_id text NOT NULL REFERENCES groups,
    name text NOT NULL,
    description text NOT NULL,
    zone text NOT NULL,
    delivery text NOT NULL,
    status text NOT NULL,
    date date NOT NULL,
    deadline text NOT NULL,
    min_cents bigint CHECK (min_cents >= 0)
);
CREATE INDEX group_events ON events (group_id, date DESC);
CREATE TABLE participants (
    event_id text REFERENCES events,
    profile_id text REFERENCES profiles,
    rsvp text NOT NULL,
    PRIMARY KEY (event_id, profile_id)
);

CREATE TABLE wishes (
    id text PRIMARY KEY,
    event_id text NOT NULL,
    owner_id text NOT NULL,
    title text NOT NULL,
    url text NOT NULL,
    notes text NOT NULL,
    currency text NOT NULL DEFAULT 'CAD' CHECK (currency = 'CAD'),
    price_cents bigint CHECK (price_cents >= 0),
    wishlist_only boolean NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    withdrawn_at timestamptz,
    FOREIGN KEY (event_id, owner_id) REFERENCES participants,
    UNIQUE (id, event_id, owner_id)
);
CREATE INDEX event_wishes ON wishes (event_id, created_at DESC, id DESC)
    WHERE withdrawn_at IS NULL;
CREATE TABLE posts (
    id text PRIMARY KEY,
    event_id text NOT NULL REFERENCES events,
    wish_id text NOT NULL UNIQUE REFERENCES wishes,
    created_at timestamptz NOT NULL
);
CREATE TABLE hearts (
    post_id text REFERENCES posts,
    profile_id text REFERENCES profiles,
    PRIMARY KEY (post_id, profile_id)
);
CREATE TABLE comments (
    id text PRIMARY KEY,
    post_id text NOT NULL REFERENCES posts,
    profile_id text NOT NULL REFERENCES profiles,
    body text NOT NULL,
    created_at timestamptz NOT NULL
);
CREATE INDEX post_comments ON comments (post_id, created_at, id);
CREATE TABLE purchases (
    id text PRIMARY KEY,
    wish_id text NOT NULL UNIQUE,
    event_id text NOT NULL,
    buyer_id text NOT NULL,
    owner_id text NOT NULL,
    created_at timestamptz NOT NULL,
    FOREIGN KEY (wish_id, event_id, owner_id) REFERENCES wishes (id, event_id, owner_id),
    FOREIGN KEY (event_id, buyer_id) REFERENCES participants,
    CHECK (buyer_id <> owner_id)
);
CREATE INDEX buyer_purchases ON purchases (buyer_id, event_id);
-- Undo removes the live purchase. The worker discards obsolete queued alerts.
CREATE TABLE outboxes (
    id text PRIMARY KEY,
    buyer_id text NOT NULL REFERENCES profiles,
    purchase_id text NOT NULL,
    kind text NOT NULL,
    created_at timestamptz NOT NULL,
    sent_at timestamptz,
    attempts bigint NOT NULL,
    next_at timestamptz NOT NULL
);
CREATE INDEX pending_alerts ON outboxes (next_at) WHERE sent_at IS NULL;
CREATE INDEX purchase_alerts ON outboxes (purchase_id, buyer_id, created_at DESC);
