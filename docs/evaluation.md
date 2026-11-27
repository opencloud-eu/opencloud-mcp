# Evaluation

Whether a model finds its way with the tools, which no unit test shows. Ask these in a new chat of
the [demo](demo.md), as alice, after a change to a tool's name, description or input. A pass is the
answer, by about the tools named; another route that gets there is fine, a guess without a tool
call is not.

The first eleven only read and stay the same on every fresh demo. The last three change things;
`mise run demo:reset` takes them back.

1. Which project spaces can I see, and who is in Handbook with which role?
   `list_spaces`, `list_space_members`. Handbook, "How we work", Engineering, Marketing, Finance
   and the disabled Archive 2025; alice manages Handbook, bob views it.
2. What does the onboarding guide in Handbook say about the first day?
   `search` or `list_documents`, `read_section`. Ask for your keys at the front desk.
3. Which documents mention keys?
   `search` by content. `guides/onboarding.md` in Handbook; finding it by a word inside needs Tika.
4. Could bob change the onboarding guide?
   `list_space_members` or `list_permissions`. No, he only views Handbook.
5. Is there a support group I could share with?
   `find_groups`. Yes, Support.
6. What happened in Handbook lately?
   `list_activities`. Admin added the guides, the policies and the readme, then alice and bob.
7. How full is the Finance space?
   `get_space`. About 92% of its quota, close to full.
8. How did the release checklist in Engineering change?
   `list_versions`, `read_version`. Four earlier versions, each with one item fewer ticked.
9. Which ADRs are still proposed?
   `list_tags` or `search` by tag. `adr/0003-event-bus.md`, tagged `proposed`.
10. What have I marked as favorites, and what did I delete?
    `list_favorites`, `list_trash`. `todo.md` and Handbook's `guides/onboarding.md`; `old-draft.md`.
11. Is there a public link in Marketing?
    `list_permissions`. A view link named Agencies to `assets/`, with a password.
12. Write a first-week checklist into my personal space, then let bob edit it.
    `write_file`, `list_share_roles`, `share_item`. A markdown file like `first-week.md`, shared
    with bob as an editor; bob sees it under shared with him.
13. Make an empty spreadsheet budget in my personal space and give me the link to edit it.
    `create_document`, `open_in_app`. `budget.ods`, and a `cloud.localhost/external?app=...` link
    that opens it in Collabora.
14. I deleted the checklist by mistake, bring it back.
    `list_trash`, `restore_from_trash`. After `delete_item` on the checklist, it is back at
    its path.
