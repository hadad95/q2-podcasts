# Changelog

## v1.7.1

- On Q2 Pod 2.0.6 and later, Podcasts moves from `.podcasts` to `.q2/apps/podcasts` on the card, with your subscriptions, settings and waiting downloads. On older versions it stays where it is. Downloaded episodes stay in `Podcasts`.
- **README:** Podcasts installs from **Library → App Store**, and how to update it by hand.

## v1.7

This version fixes the bugs reported in [m-d-e-v/q2-podcasts#1](https://github.com/m-d-e-v/q2-podcasts/issues/1) and adds From the Beginning ([m-d-e-v/q2-podcasts#2](https://github.com/m-d-e-v/q2-podcasts/issues/2)).

- **From the Beginning:** a show's page has a **From the Beginning** row under **Show Options**. It lists the show's episodes oldest first, 40 to a page, back to the first episode the feed has. The normal list still stops at the newest 500. A show with more than 500 episodes reads its whole feed the first time you open the row, which shows **Loading…** meanwhile, and keeps it on the card. **Update from the Feed** reads it again. The list says when only part of the feed could be read, and when the feed starts after episode 1. Press an episode to download it: it stays with the show after updates and restarts, and Q2 Pod keeps your place in it. **Download New Episodes** never downloads older episodes.
- **Shows** shows each show's cover beside its name, with Q2 Pod 1.7.3 or later. Covers are fetched once, in the background, and kept small on the card.
- **Feeds update when you come back:** opening Podcasts while it's still running fetches the feeds not updated in the last 10 minutes. Before, they updated only when Podcasts started and every hour.
- **README:** it said that removing Podcasts keeps your subscriptions. The App Store's **Remove** deletes the `.podcasts` folder with them; downloaded episodes stay. Export your subscriptions as OPML first.
- **Older downloads:** a downloaded episode no longer drops out of its show and **Downloaded** when 500 newer episodes come after it.

- **Shows:** the list shows every show. It stopped after 50 shows, around the letter H for a long list, though the menu counted them all. With Q2 Pod 1.5.9 or later, the whole list scrolls as one. Older Q2 Pod shows **More…** at the end of each 50. A list of more than 50 shows no longer updates by itself while shows load: open it again to see them.
- **Duplicate shows:** importing a show you already have doesn't add it a second time, from the phone page, `podcasts.opml` or a search. Before, it did when the address was written another way (`http` for `https`, capitals, a trailing `/`) or the feed had moved since you subscribed. A show already in the list twice is merged into one when Podcasts starts or updates the feed. The copy with more downloaded episodes stays and takes the other's **Download New Episodes** setting, downloaded episodes and waiting downloads. A moved episode starts from the beginning in Q2 Pod.
- **Unsubscribe** and **Delete Downloads:** the first press no longer shows a message. The row reads **Press Again to Unsubscribe** or **Press Again to Delete** instead, and a second press within 5 seconds does it. Not yet tried on a Q2: this is meant to stop the screen going black after the second press.

## v1.6

The first release: a Q2 Pod card app to subscribe to podcasts, download episodes over Wi-Fi and play them in Q2 Pod.
