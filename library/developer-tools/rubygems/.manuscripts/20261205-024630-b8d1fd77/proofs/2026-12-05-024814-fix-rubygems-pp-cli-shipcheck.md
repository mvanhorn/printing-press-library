# rubygems-pp-cli shipcheck

Loop 1 (only loop): shipcheck exit 0, 7/7 legs PASS.

resource-path:tail             static       PASS   PASS     PASS     3/3
resource-path:export           static       PASS   PASS     PASS     3/3
activity                       read         PASS   PASS     PASS     3/3
adoption                       write        PASS   PASS     FAIL     2/3
agent-context                  write        PASS   PASS     PASS     3/3
analytics                      data-layer   PASS   PASS     PASS     3/3
api                            local        PASS   PASS     PASS     3/3
attestations                   read         PASS   PASS     PASS     3/3
blast-radius                   write        PASS   PASS     FAIL     2/3
compare                        write        PASS   PASS     PASS     3/3
doctor                         local        PASS   PASS     PASS     3/3
downloads                      read         PASS   PASS     PASS     3/3
export                         data-layer   PASS   PASS     PASS     3/3
feedback                       write        PASS   PASS     PASS     3/3
gems                           read         PASS   PASS     PASS     3/3
health                         data-layer   PASS   PASS     PASS     3/3
learnings                      read         PASS   PASS     PASS     3/3
local-data                     write        PASS   PASS     PASS     3/3
lockfile                       read         PASS   PASS     PASS     3/3
owners                         read         PASS   PASS     PASS     3/3

MCP: 20 typed tools all WithReadOnlyHintAnnotation(true); novel commands annotated mcp:read-only=true.
Fixes applied before shipcheck: v2 contents object decoding in compare.

Final ship recommendation: ship
