import { CaseForm } from './followup';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SuspendForm, DecisionForm, NoticeForm, ReportForm } from './workflow';
import { SessionContext } from './session';
import type { Case, DeskVisit, FieldVisit, Session, Suspension } from './api';

const session: Session = {
  account: { id: 1, name: '試験', role: 'desk' },
  csrf_token: 'test',
};
const visit: DeskVisit = {
  id: 1,
  household_id: 2,
  label: '架空',
  visit_date: '2099-01-01',
  waste_type: 'burnable',
  schedule_status: 'scheduled',
  result: null,
  performed_at: null,
  suspension_status: null,
  followup_status: null,
  schedule_report_mismatch: false,
  assigned_to: 3,
  unreported: true,
  report: null,
  pending_suspension_ids: [],
  undelivered_suspension_ids: [],
};
const suspension: Suspension = {
  id: 1,
  visit_id: 1,
  household_id: 2,
  label: '架空',
  visit_date: '2099-01-01',
  requester_type: 'resident',
  requester_name: '',
  received_method: 'phone',
  received_at: '2026-01-01T00:00:00Z',
  received_by: 1,
  status: 'pending',
  version: 1,
  evidence_type: '',
  evidence_note: '',
  rejection_reason: '',
  decided_at: null,
  decided_by: null,
  notices: [],
};
const field: FieldVisit = {
  ...visit,
  visit_date: '2026-01-01',
  building_address: '架空',
  room: '',
  collection_point: '玄関',
  work_notes: '',
  no_waste_action: 'contact_desk',
  map_url: null,
};
const followup: Case = {
  allowed_actions: ['claim', 'close'],
  id: 1,
  visit_id: 1,
  household_id: 2,
  label: '架空',
  visit_date: '2026-01-01',
  requested: true,
  schedule_report_mismatch: false,
  status: 'open',
  version: 1,
  resolution: '',
  closed_at: null,
  closed_by: null,
  result: 'no_waste',
  reason: 'not_present',
  note: '',
  other_open_ids: [],
};
const saved = vi.fn();
const scenarios = [
  {
    name: '休止受付',
    form: () => <SuspendForm household={2} visits={[visit]} />,
    setup: () => {
      fireEvent.change(screen.getByLabelText('対象の訪問'), {
        target: { value: '1' },
      });
      fireEvent.change(screen.getByLabelText('申し出た人'), {
        target: { value: 'proxy' },
      });
    },
    input: '申出者名',
  },
  {
    name: '判断',
    form: () => <DecisionForm s={suspension} onSaved={saved} />,
    setup: () =>
      fireEvent.change(screen.getByLabelText('本人意思の確認根拠'), {
        target: { value: 'authorized_helper' },
      }),
    input: '確認根拠の記録（必須）',
  },
  {
    name: '本人連絡',
    form: () => (
      <NoticeForm s={{ ...suspension, status: 'applied' }} onSaved={saved} />
    ),
    setup: () => {},
    input: '実際の連絡相手',
  },
  {
    name: '現場報告',
    form: () => <ReportForm v={field} onSaved={saved} />,
    setup: () => {
      fireEvent.click(screen.getByRole('button', { name: 'ごみなし' }));
      fireEvent.change(
        screen.getByLabelText('実施日時（日本時間・訪問日と同日）'),
        { target: { value: '2026-01-01T09:00' } },
      );
    },
    input: '状況メモ（任意）',
  },
  {
    name: '確認完了',
    form: () => <CaseForm c={followup} onSaved={saved} />,
    setup: () =>
      fireEvent.click(screen.getByRole('button', { name: '引き受けて完了' })),
    input: '確認できた結果',
  },
];
afterEach(() => {
  vi.unstubAllGlobals();
  saved.mockClear();
});
describe('actual workflow forms retain input on failure', () => {
  for (const scenario of scenarios) {
    it.each(['network', 'validation', 'unavailable'])(
      `${scenario.name}: %s`,
      async (failure) => {
        let finish!: () => void;
        const fetch = vi.fn(
          () =>
            new Promise<Response>((resolve, reject) => {
              finish = () =>
                failure === 'network'
                  ? reject(new TypeError('Failed to fetch'))
                  : resolve(
                      new Response(
                        JSON.stringify({ message: '日時を確認してください' }),
                        { status: failure === 'unavailable' ? 503 : 422 },
                      ),
                    );
            }),
        );
        vi.stubGlobal('fetch', fetch);
        render(
          <SessionContext.Provider value={session}>
            {scenario.form()}
          </SessionContext.Provider>,
        );
        scenario.setup();
        const input = screen.getByLabelText(scenario.input) as HTMLInputElement;
        fireEvent.change(input, { target: { value: '架空の入力を保持' } });
        const form = input.closest('form')!;
        fireEvent.submit(form);
        expect(
          screen
            .getByRole('button', { name: '保存中…' })
            .hasAttribute('disabled'),
        ).toBe(true);
        fireEvent.submit(form);
        expect(fetch).toHaveBeenCalledTimes(1);
        finish();
        await screen.findByRole('alert');
        expect(input.value).toBe('架空の入力を保持');
        expect(saved).not.toHaveBeenCalled();
        expect(screen.queryByText('保存しました。')).toBeNull();
        fireEvent.submit(form);
        await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
        expect(fetch.mock.calls[1]).toEqual(fetch.mock.calls[0]);
        finish();
        await screen.findByRole('alert');
      },
    );
  }
});
