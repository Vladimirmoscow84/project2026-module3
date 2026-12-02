// view error
// resive error text (or null)

import React from 'react';
interface ErrorMessageProps{
    message: string | null;
}

export function ErrorMessage({ message }: ErrorMessageProps) {
  if (!message) return null; 

  return (
    <div style={{
      padding: '12px',
      margin: '12px 0',
      backgroundColor: '#ffebee',
      color: '#c62828',
      borderRadius: '4px',
      border: '1px solid #ef9a9a',
    }}>
      {message}
    </div>
  );
}