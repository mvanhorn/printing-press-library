import assert from 'node:assert/strict';
import {test} from 'node:test';
import {format, target} from './upwork.mjs';

const id = '~022138018434469956335';
const url = 'https://www.upwork.com/jobs/' + id + '/';

test('only accepts read commands and Upwork jobs, even with pasted URLs', () => {
  for (const args of [['apply', id], ['invitations', 'send'], ['job', url + 'apply'],
    ['job', 'https://example.org/jobs/' + id], ['job', '../settings'], ['search', ' ']]) {
    assert.throws(() => target(args));
  }
  assert.equal(target(['job', id.slice(1)]), url);
  assert.equal(target(['job', url]), url);
  assert.equal(target(['job', 'https://www.upwork.com/jobs/App-Repair_' + id + '/?source=search']), url);
  assert.equal(target(['invitations']), 'https://www.upwork.com/nx/find-work/invites');
});

test('preserves search query as text and drops tracking parameters from results', () => {
  const query = 'wordpress & php #1 + "upgrade"';
  const search = target(['search', query]);
  assert.equal(new URL(search).searchParams.get('q'), query);
  const items = [{url}, {url: url + '?source=search'}];
  assert.deepEqual(format('search', search, {items}).jobs, [{id, url}]);
  assert.deepEqual(format('invitations', '', {items: []}).invitations, []);
  assert.deepEqual(format('invitations', '', {items}).invitations, [{id, url}]);
});

test('keeps proposal ranges, distinguishes unknown cost from zero, handles both fee labels', () => {
  const activity = 'Activity on this job\nProposals:\n20 to 50\nInterviewing:\n0\nInvites sent:\n2';
  const detail = apply => format('job', url, {activity, apply});
  const result = detail('Required Connects to submit a proposal: 14\nAvailable Connects: 0');
  assert.equal(result.proposals, '20 to 50');
  assert.equal(result.interviewing, '0');
  assert.equal(result.invitesSent, '2');
  assert.equal(result.unansweredInvites, null);
  assert.equal(result.availableConnects, 0);
  assert.equal(result.requiredConnects, 14);
  assert.equal(detail('Send a proposal for: 10 Connects').requiredConnects, 10);
  assert.equal(detail('Job closed').requiredConnects, null);
});

test('encoded job slugs resolve and missing values never consume the following label', () => {
  assert.equal(target(['job', 'https://www.upwork.com/jobs/C%2B%2B-Developer_' + id + '/']), url);
  const activity = 'Activity on this job\nProposals:\nInterviewing: 3';
  const result = format('job', url, {activity, apply: ''});
  assert.equal(result.proposals, null);
  assert.equal(result.interviewing, '3');
});

test('populated invitations keep each buyer separate and empty requires an explicit marker', async () => {
  const {snapshot} = await import('./upwork.mjs');
  const {runInNewContext} = await import('node:vm');
  let links = [], empty = false;
  const root = {querySelectorAll: () => links, querySelector: () => empty};
  const page = {title:'', querySelector: key => key.includes('feed-invites') ? root : key.includes('profile_and_account')};
  const read = () => runInNewContext('(' + snapshot.toString() + ')("invitations",page)', {page,location:{pathname:'/nx/find-work/invites'}});
  assert.equal(read(), null);
  empty = true;
  assert.equal(read().items.length, 0);
  function invite(number, title) {
    const link = Object.assign(new URL('https://www.upwork.com/jobs/~'+number+'/?ref=source'), {innerText:title});
    link.closest = () => ({innerText:title+' details',querySelectorAll:()=>[link]});
    return link;
  }
  const first = invite('123456789012','First');
  const second = invite('234567890123','Second');
  links = [Object.assign(new URL('https://www.upwork.com/nx/search/jobs/'), {innerText:'Find jobs'})];
  assert.equal(read().items.length, 0);
  links.push(first,invite('123456789012','View invitation'),second);
  second.closest = () => ({innerText:'both summaries', querySelectorAll:()=>links});
  const result = format('invitations', target(['invitations']), read());
  assert.equal(result.invitations.length, 2);
  assert.equal(result.invitations[0].invitation, 'First details');
  assert.equal(result.invitations[1].invitation, null);
  assert.equal(result.invitations[1].url, 'https://www.upwork.com/jobs/~234567890123/');
});
