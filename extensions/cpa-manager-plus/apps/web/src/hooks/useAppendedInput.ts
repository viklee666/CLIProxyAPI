import { useLayoutEffect, useRef } from 'react';

// Bring a newly added blank row into view without moving focus on mount or bulk import.
export function useAppendedInput(count: number) {
  const lastInput = useRef<HTMLInputElement>(null);
  const previousCount = useRef(count);

  useLayoutEffect(() => {
    const input = lastInput.current;
    if (count === previousCount.current + 1 && input && !input.value) {
      input.focus();
    }
    previousCount.current = count;
  }, [count]);

  return lastInput;
}
