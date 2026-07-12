// Plain (non-"use server") constants shared by server actions and client
// components. LinkedIn flags accounts that send more than ~150 connection
// invitations per week, so that is the hard ceiling the weekly cap can never
// exceed — enforced in the UI, the server action, and the DB CHECK constraint.
export const MAX_WEEKLY_INVITES = 150;
