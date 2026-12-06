drop trigger if exists trg_repost_counter_softdelete on public.posts;
drop trigger if exists trg_repost_counter_row on public.posts;
drop function if exists public.fn_repost_counter();
drop index if exists public.idx_posts_reposted_from;
alter table public.posts drop constraint if exists posts_no_self_repost;
alter table public.posts drop column if exists reposted_from_post_id;

drop table if exists public.user_history cascade;
drop type if exists public.history_action;
drop table if exists public.feedback cascade;
drop table if exists public.blocks cascade;
