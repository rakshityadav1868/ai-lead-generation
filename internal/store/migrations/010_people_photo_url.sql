-- 010_people_photo_url.sql — LinkedIn profile photo for Contacts UI.
-- Voyager search/comment payloads often include a media.licdn.com vector image;
-- we store the best URL on people.photo_url for avatars (not initials-only).

alter table people
  add column if not exists photo_url text not null default '';
