-- A known torrent is seen again at every refresh and only its peers change. Room in the new
-- pages keeps the next version of the row in its page: none of the ten indexes (three of them
-- full text or trigram) is written then. The existing pages are not rewritten.
ALTER TABLE tracker_torrents SET (fillfactor = 80);
