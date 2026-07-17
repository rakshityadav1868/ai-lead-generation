// Plain (non-"use server") constants shared by server actions and client
// components.
//
// Safe automation caps (also enforced in Go outbound package):
//   - 10 invites per daily window
//   - 11 invites max in any rolling 24h
//   - 11 first messages max in any rolling 24h
//   - weekly UI ceiling below (LinkedIn community guidance ~80-100/week)
// DB CHECK still allows up to 150; product default and UI max stay conservative.
export const MAX_WEEKLY_INVITES = 70;
export const DEFAULT_WEEKLY_INVITES = 50;
export const MAX_DAILY_INVITES = 10;
export const MAX_DAILY_MESSAGES = 11;
