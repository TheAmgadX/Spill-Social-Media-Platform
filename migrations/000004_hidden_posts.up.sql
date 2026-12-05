create table if not exists public.hidden_posts (
  user_id     uuid        not null references public.users(id) on delete cascade,
  post_id     uuid        not null references public.posts(id) on delete cascade,
  created_at  timestamptz not null default now(),

  primary key (user_id, post_id)
);

create index if not exists idx_hidden_posts_user_keyset
  on public.hidden_posts (user_id, created_at desc, post_id desc);

create index if not exists idx_hidden_posts_post
  on public.hidden_posts (post_id);

grant select, insert, delete on public.hidden_posts to api_app;

alter table public.hidden_posts enable row level security;
drop policy if exists api_app_full_access on public.hidden_posts;
create policy api_app_full_access on public.hidden_posts
  for all to api_app using (true) with check (true);