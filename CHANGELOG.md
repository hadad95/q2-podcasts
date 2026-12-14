# Changelog

## v1.7

This version fixes the bugs reported in [m-d-e-v/q2-podcasts#1](https://github.com/m-d-e-v/q2-podcasts/issues/1).

- **Shows:** the list shows every show. It stopped after 50 shows, around the letter H for a long list, though the menu counted them all. With Q2 Pod 1.5.9 or later, the whole list scrolls as one. Older Q2 Pod shows **More…** at the end of each 50. A list of more than 50 shows no longer updates by itself while shows load: open it again to see them.
- **Duplicate shows:** importing a show you already have doesn't add it a second time, from the phone page, `podcasts.opml` or a search. Before, it did when the address was written another way (`http` for `https`, capitals, a trailing `/`) or the feed had moved since you subscribed. A show already in the list twice is merged into one when Podcasts starts or updates the feed. The copy with more downloaded episodes stays and takes the other's **Download New Episodes** setting, downloaded episodes and waiting downloads. A moved episode starts from the beginning in Q2 Pod.
- **Unsubscribe** and **Delete Downloads:** the first press no longer shows a message. The row reads **Press Again to Unsubscribe** or **Press Again to Delete** instead, and a second press within 5 seconds does it. Not yet tried on a Q2: this is meant to stop the screen going black after the second press.

## v1.6

The first release: a Q2 Pod card app to subscribe to podcasts, download episodes over Wi-Fi and play them in Q2 Pod.
