#!/usr/bin/env node
import {setTimeout as sleep} from 'node:timers/promises';
import {withPage} from './market-browser.mjs';

const origin = 'https://www.upwork.com';
const usage = 'upwork search <query> | upwork job <id or Upwork job URL> | upwork invitations';

export function jobId(value) {
  const id = value.match(/^~?([0-9]{12,24})$/)?.[1]
    ?? value.match(/^https:\/\/www\.upwork\.com\/jobs\/(?:[\w%.-]+_)?~(\d{12,24})\/?(?:[?#].*)?$/)?.[1];
  if (!id) throw new Error('Expected an Upwork numeric job ID or job link');
  return '~' + id;
}

export function target([command, ...args]) {
  const value = args.join(' ').trim();
  if (command === 'search' && value && !value.startsWith('-'))
    return origin + '/nx/search/jobs/?' + new URLSearchParams({q: value, sort: 'recency'});
  if (command === 'job' && args.length === 1) return origin + '/jobs/' + jobId(value) + '/';
  if (command === 'invitations' && !args.length) return origin + '/nx/find-work/invites';
  throw new Error(usage);
}

// Serialized into the tab. Only inspect rendered controls and visible page text.
export function snapshot(command, page = document) {
  const one = selector => page.querySelector(selector);
  const text = selector => one(selector)?.innerText.trim() || null;
  if (/just a moment|verify you are human|security check/i.test(page.title)
    || one('#challenge-running, #challenge-form'))
    return {error: 'Upwork requires browser verification'};
  if (/\/login|\/ab\/account-security/.test(location.pathname)) return {error: 'Sign in to Upwork'};
  if (!one('[data-test="profile_and_account"]')) return null;
  if (command === 'job') {
    const client = text('[data-test="about-client-container"]');
    // Keep every paragraph and list, skipping blocks already inside another one.
    const blocks = [...(one('[data-test="Description"]')?.querySelectorAll('p, ul, ol') ?? [])];
    const summary = blocks.filter(block => !blocks.some(other => other !== block && other.contains(block)))
      .map(block => block.innerText.trim()).filter(Boolean).join('\n\n') || null;
    const sections = [...page.querySelectorAll('section.air3-card-section')].map(s => s.innerText.trim());
    const activity = sections.find(s => s.includes('Activity on this job'));
    const apply = one('[data-cy="submit-proposal-button"]')?.closest('section')?.innerText;
    if (!client || !summary || !activity || !apply) return null;
    return {title: text('section h1, section h2, section h3, section h4'), summary,
      header: sections[0], terms: sections[2], activity, apply, client};
  }
  const invites = command === 'invitations';
  const root = invites ? one('[data-test="feed-invites"]') : page;
  if (!root) return null;
  if (invites) {
    const items = [];
    const seen = new Set();
    for (const link of root.querySelectorAll('a[href*="/jobs/"]')) {
      if (!link.innerText.trim() || link.origin !== 'https://www.upwork.com') continue;
      const id = link.pathname.match(/^\/jobs\/(?:[\w%.-]+_)?~(\d{12,24})\/?$/)?.[1];
      if (!id || seen.has(id)) continue;
      seen.add(id);
      const card = link.closest('article, [data-test="invite"], li, section');
      // A surrounding section may contain several invitations. Never attribute
      // another buyer's text to this card.
      const sameJob = card && [...card.querySelectorAll('a[href*="/jobs/"]')]
        .every(other => other.pathname === link.pathname);
      items.push({url: link.href, title: link.innerText.trim(),
        invitation: sameJob ? card.innerText.trim() : null});
    }
    if (items.length) return {items};
    return root.querySelector('[data-test="invites-empty"]') ? {items: []} : null;
  }
  if (/no jobs found|we couldn.t find any jobs/i.test(page.body.innerText.slice(0,500)))
    return {items: []};
  const cards = [...root.querySelectorAll('article')];
  const items = cards.flatMap(card => {
    const link = card.querySelector('a[href*="/jobs/"]');
    if (!link || !link.innerText.trim()) return [];
    const field = name => card.querySelector('[data-test~="' + name + '"]')?.innerText.trim() || null;
    return [{url: link.href, title: link.innerText.trim(),
      posted: field('job-pubilshed-date')?.split('·')[0].trim() ?? null,
      proposals: field('proposals-tier')?.replace(/^Proposals:\s*/, '') ?? null,
      terms: field('JobInfo'), buyer: field('JobInfoClient'), summary: field('JobDescription')}];
  });
  // Upwork renders the headings before hydrating card details.
  if (items.some(item => !item.terms && !item.buyer && !item.summary)) return null;
  return items.length ? {items} : null;
}

export function format(command, url, data) {
  if (command !== 'job') {
    const rows = data.items.map(item => {
      const id = jobId(item.url);
      return {...item, id, url: origin + '/jobs/' + id + '/'};
    });
    return {url, [command === 'invitations' ? 'invitations' : 'jobs']:
      [...new Map(rows.map(row => [row.id, row])).values()]};
  }
  const {title, summary, header, terms, activity, apply, client} = data;
  const field = label => activity.match(new RegExp('^' + label + ':\\s*([^:\\n]+)$', 'm'))?.[1] ?? null;
  // Accept 1234 or 1,234. A malformed group is unknown, never a truncated number.
  const count = label => {
    const match = apply.match(new RegExp('(?:' + label + '):\\s*(\\d{1,3}(?:,\\d{3})+|\\d+)(?!,?\\d)', 'i'));
    return match ? Number(match[1].replaceAll(',', '')) : null;
  };
  return {url, id: jobId(url), title, summary, header, terms,
    qualifications: activity.split('Activity on this job')[0].trim(),
    proposals: field('Proposals'), interviewing: field('Interviewing'), invitesSent: field('Invites sent'),
    unansweredInvites: field('Unanswered invites'), lastViewed: field('Last viewed by client'),
    requiredConnects: count('Required Connects[^:\\n]*|Send a proposal for'),
    availableConnects: count('Available Connects'),
    application: apply.split('About the client')[0].trim(), buyer: client};
}

async function main(args) {
  if (args.length === 1 && ['--help','-h'].includes(args[0])) return console.log(usage);
  const url = target(args);
  const result = await withPage(url, async read => {
    for (let attempt = 0; attempt < 30; attempt++) {
      const data = await read(snapshot, args[0]);
      if (data?.error) throw new Error(data.error);
      if (data) return format(args[0], url, data);
      await sleep(400);
    }
    throw new Error('Cannot verify signed-in Upwork ' + args[0] + ' page. Check access or page layout.');
  });
  console.log(JSON.stringify(result, null, 2));
}

if (import.meta.main) main(process.argv.slice(2)).catch(error => {
  console.error(JSON.stringify({error: error.message}));
  process.exitCode = 1;
});
