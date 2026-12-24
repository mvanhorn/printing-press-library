# Novel features brainstorm (subagent output, abridged audit trail)

Personas: Lena Keller (daily Winterthur-Zürich commuter, Halbtax), Marco Bianchi (weekend traveller with bike), Reto Frei (Home Assistant dashboard builder), Priya Nair (AI travel-assistant builder).

Candidates (16): next, price, transfers, delays, follow, coach, last, nearby, punctuality, quiet, leave-by, fare-compare, cancelled, reach, fav, commute.

Survivors (7): price 10/10, next 9/10, transfers 8/10, delays 8/10, follow 8/10, coach 7/10, last 7/10. All hand-code, all pp:data-source live.

Killed: nearby (already absorbed by locations --x/--y), punctuality (needs background polling; API throttles), quiet (folded into next --sort crowd), leave-by (thin wrapper over isArrivalTime), fare-compare (burns fare quota; folded into price --via), cancelled (folded into delays --cancelled-only), reach (no research backing), fav (plumbing), commute (composite of next+delays).

Note for retro: the subagent prompt was sent with literal BRIEF_PATH/ABSORBED placeholders unsubstituted (lane operator error); the subagent located and read the brief itself and the absorbed endpoints from the API summary, so the output was still grounded.
