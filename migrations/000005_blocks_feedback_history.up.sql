create table if not exists public.blocks (
  blocker_id  uuid        not null references public.users(id) on delete cascade,
  blocked_id  uuid        not null references public.users(id) on delete cascade,
  created_at  timestamptz not null default now(),

  primary key (blocker_id, blocked_id),
  constraint no_self_block check (blocker_id <> blocked_id)
);

create index if not exists idx_blocks_blocker_keyset
  on public.blocks (blocker_id, created_at desc, blocked_id desc);

create index if not exists idx_blocks_blocked
  on public.blocks (blocked_id);

grant select, insert, delete on public.blocks to api_app;

alter table public.blocks enable row level security;
drop policy if exists api_app_full_access on public.blocks;
create policy api_app_full_access on public.blocks
  for all to api_app using (true) with check (true);

create table if not exists public.feedback (
  id          uuid        primary key default gen_random_uuid(),
  user_id     uuid        references public.users(id) on delete set null,
  category    text        not null,
  message     text        not null,
  created_at  timestamptz not null default now(),

  constraint feedback_category_len check (char_length(trim(category)) between 1 and 50),
  constraint feedback_message_len  check (char_length(trim(message)) between 1 and 2000)
);

create index if not exists idx_feedback_user_created
  on public.feedback (user_id, created_at desc);

grant select, insert on public.feedback to api_app;

alter table public.feedback enable row level security;
drop policy if exists api_app_full_access on public.feedback;
create policy api_app_full_access on public.feedback
  for all to api_app using (true) with check (true);

create table if not exists public.user_history (
  id          uuid        primary key default gen_random_uuid(),
  user_id     uuid        not null references public.users(id) on delete cascade,
  action      text        not null,
  entity_type text,
  entity_id   uuid,
  metadata    jsonb       not null default '{}'::jsonb,
  created_at  timestamptz not null default now(),

  constraint user_history_action_len check (char_length(trim(action)) between 1 and 100)
);

create index if not exists idx_user_history_user_keyset
  on public.user_history (user_id, created_at desc, id desc);

grant select, insert, delete on public.user_history to api_app;

alter table public.user_history enable row level security;
drop policy if exists api_app_full_access on public.user_history;
create policy api_app_full_access on public.user_history
  for all to api_app using (true) with check (true);