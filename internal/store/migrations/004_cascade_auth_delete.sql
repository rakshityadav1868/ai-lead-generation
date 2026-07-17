-- 004_cascade_auth_delete.sql - Add cascade delete from public.users to auth.users

-- 1. Clean up any public.users rows that don't exist in auth.users to prevent FK violations
delete from public.users where id not in (select id from auth.users);

-- 2. Add foreign key constraint to cascade delete when a user is deleted from auth.users
alter table public.users
  drop constraint if exists users_id_auth_fk,
  add constraint users_id_auth_fk foreign key (id) references auth.users(id) on delete cascade;
