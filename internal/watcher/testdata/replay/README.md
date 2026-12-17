# Replay recordings

`TestReplay` runs extraction and agreement over every directory here: `run.json`
is what a watcher run saw and `expect.json` is the status and date it should
reach.

## These three were rebuilt, not captured

They were assembled on 2026-12-16 from the published articles about the October,
November and December 2026 announcements. Headlines, links and publication times
come from the articles; times shown without a zone are read as PKT. Each
`summary` is the opening words of the article, not the feed's own description
(one is empty). `now` is a chosen time inside that month's watch window. A live
run would also hold unrelated items, and would have reached some of these
outlets only through Google News.

So they check that real headlines are read correctly. They do not check feed
parsing. Rebuilding them already paid off: "Jumada-ul-Sani", as one outlet
spelled it, was not recognised until then.

## Adding a real one

Download the `watcher-run` artifact of a Watch run, put its `run.json` in a new
directory named for the date and month, and write the `expect.json` you believe
is right:

```json
{ "status": "proposed", "date": "2026-12-11" }
```

`status` is `proposed`, `conflict` or `no-announcement`; `date` is set only for
`proposed`.
