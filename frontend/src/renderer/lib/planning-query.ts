/** Query-key prefix of ideas, documents and versions; planning events invalidate it. */
export const planningQueryRoot = ["planning"] as const;

/** Planning chats also follow session activity, so session events invalidate it too. */
export const planningChatsQueryRoot = ["planning-chats"] as const;
