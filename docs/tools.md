# Tools

The space is an ordinary argument of each tool that works in one, by its name or its id as
`list_spaces` gives it.

Each tool carries MCP annotations that say what it does to the user's OpenCloud: one that reads
has `readOnlyHint`, one that adds has `destructiveHint` false, one that replaces or removes
something has `destructiveHint` true; `idempotentHint` where a second call changes nothing more.
The server asks for no confirmation itself; approving a writing call is the client's job.

Each section below is a toolset: `spaces`, `files`, `search`, `trash`, `versions`, `sharing`,
`people`, `tags`, `activity` and `apps`. `--toolsets` offers only the ones it names, which keeps
what a model reads of the tools short; `--read-only` offers only the tools with `readOnlyHint`, a
limit the client cannot talk the server out of. The resources stay either way.

API is what the tool talks to: Graph is LibreGraph under `/graph`, WebDAV the spaces under
`/dav/spaces`, OCS the notifications under `/ocs`, the app provider `/app`. Graph comes first, it finds an item by its path
(`/v1.0/drives/{id}/root:/<path>`); WebDAV only where OpenCloud 9.0.0 serves no working Graph
route: reading and writing content, creating folders, moving, copying, deleting, trash,
versions and previews.

The errors say what went wrong in a sentence a model can pass on: the token was refused, there is
no such space, the file is not in the space, the path leads outside the space (`../` is refused,
never folded back in), the path is taken and nothing is to be overwritten, the user may not do
it there, like a viewer writing, or OpenCloud still processes a file just uploaded, as it scans it
or extracts its text, and gives it out a moment later.

A folder others share with the user is a space of its own, of the type `mountpoint`, named like the
folder: the tools take the paths below it, as in any other space. OpenCloud finds no path below a
mountpoint's id, so the server looks it up below the shared folder in its owner's space, and
answers with the mountpoint and the path below it. Versions and activities there need a role
that may see who it is shared with, which "Can edit" is not.

## Spaces

| Tool                  | Kind    | API   | What it does                                                                       |
| --------------------- | ------- | ----- | ---------------------------------------------------------------------------------- |
| `list_spaces`         | reads   | Graph | the spaces the user sees: personal, project spaces, shares, with name, id, etag, quota and link |
| `get_space`           | reads   | Graph | one space with description, quota and use, readme and image                        |
| `create_space`        | adds    | Graph | a project space with name, description and quota                                   |
| `update_space`        | changes | Graph | name, description, readme, image or quota of a space                               |
| `disable_space`       | changes | Graph | disables a project space, its content stays                                        |
| `restore_space`       | adds    | Graph | enables a disabled project space again                                             |
| `delete_space`        | changes | Graph | deletes a disabled project space for good                                          |
| `list_space_members`  | reads   | Graph | who has access to a space, with role, and its links                                |
| `add_space_member`    | adds    | Graph | gives a user or group access to a project space with a role                        |
| `update_space_member` | changes | Graph | role or expiry of a member                                                         |
| `remove_space_member` | changes | Graph | takes a member's access away                                                       |

A vault, a project space OpenCloud's web app encrypts end to end, is listed with `vault` set, and
the tools of this section work on it, except for its readme and image. Its names and contents reach
the server only encrypted, the key stays in the browser, so every tool that reads or changes its
files refuses it and says so; the search across all spaces, the trash across all spaces,
`list_shared_by_me` and the resources leave it out. OpenCloud does not tell a user who is no member
of the vault that a file or folder shared with them is from one, so the server knows it by the
shape of its encrypted name and treats it the same; a plain item shared from a project space whose
name happens to have that shape is refused too. `get_item` by id refuses what is in none of the
spaces the user sees, like a file of a share they have not accepted, as nothing tells whether that is
from a vault. `list_shared_with_me` and the notifications still show the encrypted name.

## Files and folders

| Tool              | Kind    | API    | What it does                                                                                         |
| ----------------- | ------- | ------ | ---------------------------------------------------------------------------------------------------- |
| `list_folder`     | reads   | Graph  | the files and folders in a folder of a space, with their sizes, types, tags and links                |
| `read_file`       | reads   | WebDAV | a file as text: as written, a PDF by its text layer, an office document as markdown                  |
| `read_section`    | reads   | WebDAV | one section of a markdown or office document by its heading                                          |
| `write_file`      | changes | WebDAV | creates a text file with its folders, or replaces one                                                |
| `get_item`        | reads   | Graph  | a file or folder by path or id, with permissions, tags, favorite, shares, photo details and its link |
| `create_folder`   | adds    | WebDAV | a folder with the folders above it                                                                   |
| `move_item`       | changes | WebDAV | moves or renames within its space; across spaces copy, then delete                                   |
| `copy_item`       | changes | WebDAV | copies, also into another space                                                                      |
| `delete_item`     | changes | WebDAV | deletes into the trash                                                                               |
| `add_favorite`    | adds    | Graph  | marks a favorite                                                                                     |
| `remove_favorite` | changes | Graph  | unmarks a favorite                                                                                   |
| `list_favorites`  | reads   | Graph  | the user's favorites, in one space or all                                                            |
| `preview_image`   | reads   | WebDAV | an image or a document as a picture that fits a box, 512 pixels by default                           |

`read_file` reads office documents without another service, by their content and not their name:

- a `docx` or `odt` as markdown with its headings, lists and tables. Every list has dashes, and
  headers, footers, footnotes, comments and pictures are left out.
- an `xlsx` or `ods` as a heading and CSV per sheet, so `read_section` opens a single sheet. Numbers
  are written plainly and dates as ISO 8601, a formula is its last result, empty rows are left out.

Reading stops after 1 MiB of text, and says so. A document whose XML inflates past 64 MiB is refused,
as is one with a password. Presentations are not read.

## Documents and search

| Tool             | Kind  | API    | What it does                                                                                                                  |
| ---------------- | ----- | ------ | ----------------------------------------------------------------------------------------------------------------------------- |
| `list_documents` | reads | Graph  | the documents of one space as resource links, with title, size and modification                                               |
| `search`         | reads | Graph  | OpenCloud's own search in one space or all, by words, folder, tags, type, date, size, favorites or KQL, sorted and with aggregations; see [Search](#search) |

## Trash

| Tool                 | Kind    | API    | What it does                                   |
| -------------------- | ------- | ------ | ---------------------------------------------- |
| `list_trash`         | reads   | WebDAV | what was deleted in a space, or in all of them |
| `restore_from_trash` | adds    | WebDAV | brings a deleted item back                     |
| `delete_from_trash`  | changes | WebDAV | deletes one item from the trash for good       |
| `empty_trash`        | changes | WebDAV | deletes everything in the trash for good       |

A share received has no trash of its own: what is deleted in it is in the trash of the space it is
shared from, and `list_trash` of all spaces passes it by.

## Versions

| Tool              | Kind    | API    | What it does                             |
| ----------------- | ------- | ------ | ---------------------------------------- |
| `list_versions`   | reads   | WebDAV | the earlier versions of a file           |
| `read_version`    | reads   | WebDAV | an earlier version as text               |
| `restore_version` | changes | WebDAV | makes an earlier version the current one |

## Sharing

| Tool                  | Kind    | API   | What it does                                                                                   |
| --------------------- | ------- | ----- | ---------------------------------------------------------------------------------------------- |
| `list_share_roles`    | reads   | Graph | the roles a share or member can have                                                           |
| `list_permissions`    | reads   | Graph | the shares and links of a file or folder                                                       |
| `share_item`          | adds    | Graph | shares with users or groups, with a role and an expiry                                         |
| `create_link`         | adds    | Graph | a public link to a file, folder or space, with access, password and expiry; or an internal one |
| `update_permission`   | changes | Graph | role, expiry, access or name of a share or link                                                |
| `set_link_password`   | changes | Graph | sets the password of a link                                                                    |
| `remove_permission`   | changes | Graph | stops a share, deletes a link                                                                  |
| `list_shared_with_me` | reads   | Graph | what others share with the user                                                                |
| `list_shared_by_me`   | reads   | Graph | what the user shares, with people, as public links or both                                     |
| `accept_share`        | adds    | Graph | accepts a share                                                                                |
| `decline_share`       | changes | Graph | declines a share, or removes an accepted one                                                   |
| `hide_share`          | changes | Graph | hides a share, or shows it again                                                               |

## People

| Tool          | Kind  | API   | What it does                                |
| ------------- | ----- | ----- | ------------------------------------------- |
| `get_me`      | reads | Graph | the signed-in user with language and groups |
| `find_users`  | reads | Graph | users by a part of name or mail             |
| `find_groups` | reads | Graph | groups by a part of the name                |

## Tags

| Tool          | Kind    | API   | What it does          |
| ------------- | ------- | ----- | --------------------- |
| `list_tags`   | reads   | Graph | the tags in use       |
| `add_tags`    | adds    | Graph | tags a file or folder |
| `remove_tags` | changes | Graph | takes tags off        |

## Activity and notifications

| Tool                    | Kind    | API   | What it does                                       |
| ----------------------- | ------- | ----- | -------------------------------------------------- |
| `list_activities`       | reads   | Graph | what happened to a file, folder or space, newest first |
| `list_notifications`    | reads   | OCS   | the user's notifications                           |
| `dismiss_notifications` | changes | OCS   | dismisses notifications                            |

## Apps

| Tool              | Kind  | API          | What it does                                                |
| ----------------- | ----- | ------------ | ----------------------------------------------------------- |
| `list_apps`       | reads | app provider | the apps OpenCloud opens files with, by file type           |
| `open_in_app`     | reads | app provider | the link that opens a file in an app, like an office editor |
| `create_document` | adds  | app provider | an empty office document of a type an app makes             |

## Left out

On purpose, no tool for:

- documents from a template: OpenCloud 9.0.0 makes only empty ones (`/app/new` answers "template is not implemented")
- admin and education routes, guest invitations, federation (OCM, ScienceMesh), WOPI: not a
  user's business, or between servers
- app tokens and passwords: an assistant does not make or change credentials
- locks: a lock an assistant forgets blocks people
- archives: a zip is no use to a model
- the event stream: `subscriptions/listen` carries the changes already
- personal data export, settings and language
- binary files: a model writes text; an upload from a URL would let the server fetch from anywhere
- shortcuts, duplicating a space, a space from chosen files: a model does them with `write_file`,
  `create_space` and `copy_item`
- the files of a vault: decrypting them would take the vault's password, which would end its
  encryption end to end

## Resources

Every markdown, text, CSV, PDF or office document (docx, xlsx, odt, ods) is a resource:

```
opencloud:///spaces/<space id>/<path>
```

each segment path-escaped, also served as the template `opencloud:///spaces/{space}/{+path}`.
The template completes (`completion/complete`): `space` to the ids of the spaces, vaults aside,
whose name or id starts with what is typed, `path` to the documents and folders, a folder with a trailing `/`, in
the folder up to the typed path's last `/`.

- `resources/list` gives the documents of one space per page; the cursor names the next space.
  The first page leads with the query guide and, for a client that shows them, the [views](#views).
  For one space alone, `list_documents` gives the same entries.
- A resource has `name` (its path), `title` (a markdown document's first heading, else the file
  name), `mimeType`, `size` and `annotations.lastModified` (RFC 3339).
- `resources/read` gives one text content as `read_file` does; a PDF or an office document reads as
  `text/plain`. A document that is not there, or that the user does not see, answers `-32002`.
- Changes are told on `subscriptions/listen` (2026-07-28): `notifications/resources/list_changed`
  when a space's root etag moved, and `notifications/resources/updated` for a subscribed document
  whose etag or modification time moved. While a listen is open, the server compares the root
  etags every `--watch-interval` and lists only the folders whose etag moved on the way to a
  subscribed document. Nothing outlives the listen.
- A client can notice changes cheaply without a listen: the `etag` of a space in `list_spaces` and
  `list_documents` moves with anything inside it, and each resource's `size` and `lastModified`
  move with the document.
- The cache hints of 2026-07-28 (`ttlMs`, `cacheScope`) are `private` on every result. The tool
  and template lists, `server/discover`, the views and the query guide may be kept for five
  minutes; the documents and `resources/list` are stale at once.

The older `resources/subscribe` is answered, but the stateless server has no stream to tell a
change on; a client of that revision re-reads.

## Views

A host that speaks [MCP Apps](https://github.com/modelcontextprotocol/ext-apps) shows the result
of some tools in a view of its own instead of the text alone; any other client reads the text, as
before. A tool with a view names it in `_meta.ui.resourceUri`, the view is a resource of type
`text/html;profile=mcp-app`, and the page draws the tool's `structuredContent`. The view's own
`_meta.ui` comes in the listing and in the document of `resources/read`, where hosts such as
LibreChat read it: `prefersBorder` is false, as a card draws its own, and the CSP's
`resourceDomains` names the origin of OpenCloud's links to its spaces, which need not be the
`OPENCLOUD_URL` the server reaches it at, as LibreChat opens a view's link only to an origin the
CSP names.
Every tool result names the tools the server offers in `_meta["opencloud.eu/tools"]`, and a view
offers a click only where its tool is among them: under `--read-only` or `--toolsets` the actions
of the left-out tools are not there. Where a host passes no `_meta`, a view offers every click its
host allows.

Every view has back and refresh as icons at the top right. Back shows the host's result again
without a call, after clicks that moved away from it. Refresh reads the page anew: a result of a
tool that only reads names its call in `_meta["opencloud.eu/again"]`, as a host need not tell a
view which tool called it, and the view repeats that. A change names none and is never repeated:
the view reads the folder, space or shares it showed instead, and where there is nothing to read,
refresh is disabled.

Which views there are is decided twice:

- `--views` names the views the server offers, `browser`, `shares` and `history`, all
  by default, `none` for none. A tool whose view is left out has no `_meta.ui` and answers as text
  alone, and its description says nothing of a view; with no tool in a view the server gives no
  instructions.
- A client says whether it shows views: MCP Apps has it name the extension
  `io.modelcontextprotocol/ui` with the type `text/html;profile=mcp-app` in its capabilities. A
  client that does not gets the tools without views, and no instructions. Whether to show views
  is the host's setting, per user where the host has one.

The server learns a client's capabilities from `initialize` on stdio, and from every request of a
client that sends them in `_meta`, as the protocol of 2026-07-28 does. Over HTTP the server keeps
no session, so a client of an older protocol names them only in `initialize`: it gets the
instructions as its capabilities say, and the tools with their views, as if it showed them. For a
client like that which shows none, `--views none` leaves them out.

The tools that list spaces, folders or files share one view, `ui://opencloud/browser`, as a host
such as LibreChat shows one view at a time. The view tells the tools' results apart by their shape
and starts each under a breadcrumb from Spaces:

| Tool                        | What it shows                                                                                           |
| --------------------------- | ------------------------------------------------------------------------------------------------------- |
| `list_spaces`               | the spaces as tiles, personal first, each with its quota, a disabled one or a vault marked              |
| `get_space`                 | a space with its description, its quota as a bar, readme and link; a vault marked, no browsing          |
| `list_folder`               | a folder as a table, folders first, sortable by name, size and change, with tags                        |
| `get_item`                  | a file or folder: type, size, change, tags, shares, what the user may do, and a photo's details         |
| `search`, `list_favorites`  | the hits as a table, best first, each with its space and folder and the words that matched              |
| `list_tags`                 | the tags in use, each a button that searches for it                                                     |
| `list_documents`            | the readable documents of a space as a table, each with its title, opening its details                  |
| `list_apps`                 | the apps OpenCloud opens files with as a table, with the types each opens and creates                   |
| `list_trash`                | the trash as a table, newest first, each with its space and folder, sortable by name, size and deletion |
| `list_shared_with_me`       | what others share as a table: by whom, the role, and whether it is accepted or hidden                   |
| `list_shared_by_me`         | what the user shares as a table, each with the people, their roles and its links, opening in OpenCloud  |
| `read_file`, `read_section` | the text: markdown rendered, other text as written, with a button that opens the file in OpenCloud      |
| `preview_image`             | the picture of the file, with a button that opens it in OpenCloud                                       |

A change shows its result in the browser too. `create_space`, `update_space`, `disable_space` and
`restore_space` show the space as `get_space` does, read again after the change, a disabled one
marked. `write_file`, `create_folder`, `move_item`, `copy_item` and `delete_item` show the folder
the item is in after, as `list_folder` does, with its path in `changed` and its row marked; a copy
into another space shows the folder there, and a deleted item leaves its folder without a mark.
`restore_from_trash`, `restore_version`, `add_tags` and `remove_tags` show the folder of the item
the same way; the tags the item has after `add_tags` or `remove_tags` are in their text and on its row.
When that read fails, the view shows less, and the change still counts as done.

A document reads the same wherever it opens, from `read_file`, `read_section` or a click on Read:
markdown rendered with GitHub's tables, strikethrough and task lists, other text as written, under
the breadcrumb to its folder. The view gets the text as the model does, cut at the same length,
without the outline, in `structuredContent`, where a client that shows no views does not get it a second time; a link in the markdown opens through the host, an image shows its words.

`list_permissions` and `list_space_members` show who has access in `ui://opencloud/shares`, under
the name of the file, folder or space and a button that opens it in OpenCloud: people and groups
with their roles, then the links with their kind, a lock for a password, and their address with a
button that copies it. Each shows its expiry. The view asks for `clipboardWrite` in its
`_meta.ui.permissions`; where the host's frame refuses the clipboard anyway, the button goes and the
address stays to select. `share_item`, `create_link`, `update_permission`, `set_link_password`,
`remove_permission` and the tools that add, update or remove a space member show their result there
too: all shares and links of the item read again after the change, with the ones it made or changed
marked by their ids in `changed`. A password never comes back, a link only says it has one. `get_me`
shows the user there with login, language and groups, and `find_users` and `find_groups` the people
they found for what was looked for.

`list_versions` and `list_activities` show a timeline in `ui://opencloud/history`, under the name of
the file, folder or space, its space and folder. `list_versions` puts the file as it is now on top,
with a button that opens it in OpenCloud, then each earlier version, newest first, with its size and
when it was written; when the file itself cannot be read, the versions show alone. `read_version`
shows what changed from the version to the file now, line by line, with long runs of lines both
share folded; for a client that shows views it reads the file too, and its text for the model is the version alone. When the
file now cannot be read as text, the view shows the version as written. `list_activities` shows
who did what and when, newest first, each with the initials of who did it.
`list_notifications` shows the user's notifications there too, newest first, each with what it is
about and when. When the host offers `serverTools`, each has a button that dismisses it with
`dismiss_notifications`, which the host may confirm first; `dismiss_notifications` shows the
notifications left after it.

A view is one page with its script and style inline and fetches nothing: the host loads it in a
sandboxed frame, and everything it shows comes through the host from the tool's result. When the
host offers `serverTools`, a click moves within the view by calling the tools through the host: a
tile opens its space with `get_space`, the breadcrumb, a folder or a hit's folder opens with
`list_folder`, and Spaces with `list_spaces`. Otherwise a click opens OpenCloud, and a file always
does. A row of a folder, of hits or of documents has a menu: for a document the server reads as
text, Read, when the host offers `serverResources`, which reads the document's
[resource](#resources) and shows it in place, markdown as markdown; Open in OpenCloud, and when the
host offers
`serverTools`, Details, which shows the item with `get_item`, for a file Open in app, which follows
the link `open_in_app` gives, Rename, which asks for the new name and calls `move_item`, and Delete,
which asks first and calls `delete_item`. A folder has a New folder button then, which asks for the
name and calls `create_folder`. The view asks in a dialog of its own, since a host's prompt before a
tool shows only its arguments. A row of the trash has one too: Restore by `restore_from_trash`,
which shows the folder it is back in, and Delete for good, which asks first and calls
`delete_from_trash`; the trash of one space has an Empty trash button, which asks first and calls
`empty_trash`. Both show the trash read again after. A search has filter chips over its hits, for
the type, the tags of the hits and when it changed, and each change searches again with what
`search` was asked otherwise. A row of what others share has a menu when the host offers
`serverTools`: Accept or Decline, and Hide or Show, by `accept_share`, `decline_share` and
`hide_share`, and the row takes the share as the tool gives it after. Views are React components
with shadcn/ui on the official ext-apps SDK, in OpenCloud's light or dark colors as the host's theme
says and in the host's font; `mise run ui` builds them, see [Install](../README.md#install). They
speak the language of the host's `locale`, German or English, and English for any other; a date
takes the locale as it is. A language is one file in `internal/tools/ui/src/locales`. What OpenCloud
and the server write, like an error, an activity or a role, stays as they write it.

A host shows the view to the user, but hands the model only the result's text, and the model
lists it again below the view, a document read too. The server's instructions and the descriptions
of these tools both tell it not to, and point to a single `search` with the space, the folder and
`type` file for every file below a folder instead of a `list_folder` per folder, as every call opens
a view of its own.
Both, as a host may pass either: LibreChat fetches a server's instructions only when it connects at
its start, which it cannot for a server behind OAuth; the demo gives it their text as
`serverInstructions` instead. LibreChat v0.8.9 asks the user before every tool a view calls, but
not before a resource it reads, and opens no view by itself; neither can be turned off.

## Search

`search` is OpenCloud's search service, the same one the web UI's search bar uses. `search`
and `list_favorites` are LibreGraph's `POST /v1beta1/search/query`, which takes OpenCloud's query
language, KQL, as it is; one space is a `scope:"<space id>"` term in front of the query, all of
them is the query alone. A folder others share is such a scope only in an OpenCloud after 9.3.0
(opencloud-eu/opencloud#4411): 9.3.0 finds nothing in it alone, but does among every space.

That route came with OpenCloud 9.3.0. An earlier one answers it with 404; `search` then says to
start the server with `--no-graph-search`. With it, `search` and `list_favorites` are the WebDAV
`REPORT` with `search-files` on `/dav/spaces/<space id>` for one space, or on `/dav/spaces/` for
all of them, as the web UI sends it. `search` then takes the filters below and `limit`, and offers
no `sortBy`, `descending`, `offset` or `aggregations`, and its hits carry no facets.

The inputs become one query, each a term of a form that OpenCloud's search parity report proves
on both of its engines, bleve and OpenSearch, joined by `AND`:

| Input                             | Term                                                           |
| --------------------------------- | -------------------------------------------------------------- |
| `query`                           | `(name:"*word*" OR content:"word")` for each word              |
| `kql`                             | `(the query)`, as it is                                        |
| `folder`                          | `path:"./folder"`, the folder and below                        |
| `tags`                            | `tag:("tag")` for each                                         |
| `type`                            | `mediatype:pdf`, a kind or a MIME type                         |
| `modifiedAfter`, `modifiedBefore` | `mtime>"2026-01-31T00:00:00Z"`, `mtime<"2026-02-01T00:00:00Z"` |
| `largerThan`, `smallerThan`       | `size>1000`, `size<1000`                                       |
| `favorites`                       | `is:favorite`, which the service makes the user's favorites    |

`sortBy` and `descending` order the hits by a field spelled like the property of a hit: `name`,
`size`, `mimeType`, `lastModifiedDateTime`, or any single-valued property of a facet as
`facet.property`, like `photo.takenDateTime`, `audio.year` or `image.width` (`mtime` is refused as
not sortable); an OpenCloud before opencloud-eu/opencloud#3298 refuses any order. `offset` and
`limit` page through them. Each hit carries the facets OpenCloud extracted from the file: `audio`
(artist, album, title, genre, year, duration), `photo` (camera, exposure, when it was taken),
`image` (width, height) and `location`.

`aggregations` ask for counts or measures over everything the query matches, besides the hits
or instead of them (`limit` left out gives none then). An aggregation names a field and is one of

- buckets by value: `{"field": "audio.artist", "size": 10}`, the most frequent first and 10 of
  them when `size` is left out, or by
  `sortBy` `keyAsString` or `keyAsNumber`, `descending` or not, `minimumCount` dropping the rare
- buckets by `ranges`: `{"field": "photo.takenDateTime", "ranges": [{"from": "2026-01-01T00:00:00Z", "to": "2026-02-01T00:00:00Z"}]}`,
  bounds as numbers or RFC 3339 dates, from inclusive to exclusive, an empty bound open
- a `metric`: `{"field": "audio.duration", "metric": "sum"}`, also `avg`, `min` and `max`

and may carry `subAggregations` within each bucket, three levels deep: the artists, each with
their albums, each with the sum of its duration. The answer is an outline in the text and the
aggregations as they come in the structured content. A field is spelled like the property of a
hit, not like the query's field: `name`, `size`, `mimeType`, `lastModifiedDateTime`,
`@libre.graph.tags`, and any property of a facet as `facet.property`, of `audio`, `photo`, `image`
and `location`, like `audio.artist` or `photo.cameraModel`; `mediatype`, `mtime` and a property no
facet has are refused as unknown. A date field, `lastModifiedDateTime` or `photo.takenDateTime`, is
aggregated by `ranges` only.

A search that names nothing to look for is refused, unless it asks for aggregations: those are
then over every file the user sees, like the songs per artist with `{"field": "audio.artist"}` alone.

`list_favorites` is that last term alone. The report itself is `internal/kql/parity.md`, as
OpenCloud writes it for the version in `internal/kql/version`; `mise run kql` fetches it again
after that version moves. The server shows the model the language by the report's examples, as
the resource `opencloud:///search/kql`, and answers a query OpenCloud refuses with OpenCloud's
reason and the report's examples of the fields the query used.

Each query goes through OpenCloud's own parser (`pkg/kql` of the OpenCloud module) before it is
sent, so a query OpenCloud cannot read is refused at once with OpenCloud's reason. Two mistakes
OpenCloud answers with an empty result instead of an error: a range of no number or date
(`size>abc`, which the parser reads as words) and a field it does not know. A search that finds
nothing names either, a field counting as unknown when the report uses it nowhere.

What it finds depends on the instance. Out of the box OpenCloud indexes names and metadata only,
so a search finds files by name. With content extraction (Apache Tika, `SEARCH_EXTRACTOR_TYPE=tika`)
it finds words inside documents too; the [demo](demo.md) runs Tika. Indexing runs in the
background, so a file just written may not be found at once.
