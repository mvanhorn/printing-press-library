# Phase 4.85 output review findings (rijksmuseum-pp-cli)

status: WARN (2 warnings, both fixed)

1. format-bugs (warning, FIXED): objects credited only through an AttributeAssignment (e.g. SK-A-3343 "Landscape with Ruins", Ruisdael "mentioned on object") had an empty maker, so `object cite` printed "Unknown maker". Fix: `appendAssignedMakers` reads produced_by.part[].assigned_by[].assigned plus the English creator statement (AAT 300435417), qualifier stripped. Test: TestFlattenObjectAssignedMaker.
2. format-bugs (warning, FIXED): citations printed raw vocabulary labels ("canvas, oil paint (paint)"). Fix: `citationMedium` drops parenthetical qualifiers and renders one paint on one support as "oil on canvas". Test: TestCitationMedium.

Verified OK: object related excludes the source object; maker works sorted by date within the page; Rembrandt decade histogram plausible; long Night Watch English title comes from source data.
