import React, { useState } from 'react';
import { Button, FormItem, Input, Group, Panel, PanelHeader} from '@vkontakte/vkui';
import { ErrorMessage } from './ErrorMessage';
import { login } from '../api/mockApi';

interface LoginPanelProps {
    onSuccess: () => void; //call after success login
}

export function LoginPanel({ onSuccess}: LoginPanelProps) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();  //do not reload page

    //check before sending
    if (!email.trim() || !password.trim()) {
      setError('Заполните email и пароль');
      return;
    }

    setError(null);
    setLoading(true);

    try {
      await login(email, password);
      // success  - save token
      localStorage.setItem('edu_token', 'mock-token');
      onSuccess(); // change page
    } catch (err: any) {
      setError(err?.error?.message || 'Что-то пошло не так');
    } finally {
      setLoading(false);
    }
  };

  return (
    <Panel>
      <PanelHeader>Вход</PanelHeader>
      <Group>
        <form onSubmit={handleSubmit}>
          <FormItem top="Email">
            <Input
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="learner-a@example.invalid"
            />
          </FormItem>
          <FormItem top="Пароль">
            <Input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="passwordA123456"
            />
          </FormItem>
          <ErrorMessage message={error} />
          <FormItem>
            <Button type="submit" size="l" stretched disabled={loading}>
              {loading ? 'Вход...' : 'Войти'}
            </Button>
          </FormItem>
        </form>
      </Group>
    </Panel>
  );
}