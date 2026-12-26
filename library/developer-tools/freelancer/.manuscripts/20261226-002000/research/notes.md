# Freelancer.com public API: research notes

Run: 20261226-002000 (cli-printing-press main at c13333ac, after 4.36.2)
API: Freelancer.com REST API, https://www.freelancer.com/api
Source: the developer documentation at https://developers.freelancer.com and one request per endpoint without a token.

## Endpoint recon

Fifteen GET paths answer without a token and are in `spec.json`:

- `/projects/0.1/projects/active/`: search open projects. Useful parameters: `query`, `jobs[]`, `project_types[]`, `min_avg_price`, `max_avg_price`, `from_time`, `sort_field`, `limit`, `offset`, and the projections `compact`, `job_details`, `upgrade_details`, `owner_info`.
- `/projects/0.1/projects/{id}/`: one project.
- `/projects/0.1/projects/{id}/bids/`: bids on a project.
- `/projects/0.1/jobs/`, `/jobs/search/`, `/categories/`, `/budgets/`, `/currencies/`: reference data.
- `/projects/0.1/reviews/`: reviews.
- `/users/0.1/users/{id}/`, `/users/directory/`, `/reputations/`: public user data.
- `/contests/0.1/contests/`: contests.
- `/common/0.1/countries/`, `/common/0.1/timezones/`: reference data.

Left out because they answer 401 without a token: `/projects/0.1/bids/`, `/users/0.1/self/`, `/messages/0.1/threads/`.

## Observations

- Every response is wrapped in `{status, result, request_id}`.
- The rate limit reported by response headers is 200 calls a minute and 1,000 an hour.
- `sort_field=time_submitted` returns newest first. It is not in the documentation.
- `owner_info=true` adds the employer's country, review count and payment verification to a listing.
- Sealed bids come back with `amount: 0` and `sealed: true`.
- Budgets are in the project's currency; `currency.exchange_rate` converts to USD.

## Decisions

- Read only. The spec holds GET paths only, and a transport hook refuses any other method in the CLI and the MCP server.
- No authentication. Endpoints that need a token are not included.
- Four hand-written commands sit on top of the generated ones: `fresh`, `find`, `project`, `bids`.

## Terms

Unofficial tool, not affiliated with Freelancer. Use of the API and its data is governed by Freelancer's terms and API terms.
