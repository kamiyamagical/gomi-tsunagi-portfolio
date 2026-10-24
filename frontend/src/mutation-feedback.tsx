import { useMutation } from './workflow-mutation';
export function Feedback({ m }: { m: ReturnType<typeof useMutation> }) {
  return (
    <div aria-live="polite">
      {m.error && (
        <p role="alert" className="error">
          {m.error}{' '}
          入力は保持しています。内容と最新状態を確認して再送してください。
        </p>
      )}
      {m.success && <p className="notice">{m.success}</p>}
    </div>
  );
}
