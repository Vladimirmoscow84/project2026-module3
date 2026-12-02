import React, { useState } from 'react';
import { Button, FormItem, Input, Group, Panel, PanelHeader, File } from '@vkontakte/vkui';
import { ErrorMessage } from './ErrorMessage';
import { uploadResume, createAnalysis } from '../api/mockApi';

interface CreateAnalysisPanelProps {
  id: string;
}

export function CreateAnalysisPanel({ id }: CreateAnalysisPanelProps) {
  const [file, setFile] = useState<File | null>(null);
  const [vacancyText, setVacancyText] = useState('');
  const [resumeId, setResumeId] = useState<number | null>(null);
  const [score, setScore] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  // loading file (first step)
  const handleUpload = async () => {
    if (!file) {
      setError('Выберите файл');
      return;
    }
    setError(null);
    setLoading(true);
    try {
      const resume = await uploadResume(file);
      setResumeId(resume.resume_id);
      setError(null);
    } catch (err: any) {
      setError(err?.error?.message || 'Ошибка загрузки');
    } finally {
      setLoading(false);
    }
  };

  // start analysis (second step)
  const handleAnalyze = async () => {
    if (!resumeId || !vacancyText.trim()) {
      setError('Сначала загрузите резюме и введите вакансию');
      return;
    }
    setError(null);
    setLoading(true);
    try {
      const analysis = await createAnalysis(resumeId, vacancyText);
      setScore(analysis.result?.score ?? null);
    } catch (err: any) {
      setError(err?.error?.message || 'Ошибка анализа');
    } finally {
      setLoading(false);
    }
  };

  return (
    <Panel id={id}>
      <PanelHeader>Загрузка резюме</PanelHeader>
      <Group>
        <FormItem top="Файл резюме">
          <input
            type="file"
            onChange={(e) => setFile(e.target.files?.[0] ?? null)}
          />
        </FormItem>
        <FormItem>
          <Button size="l" stretched onClick={handleUpload} disabled={loading || !file}>
            {loading ? 'Загрузка...' : 'Загрузить резюме'}
          </Button>
        </FormItem>

        {resumeId && <p style={{ padding: '0 16px' }}>Резюме загружено (ID: {resumeId})</p>}

        <FormItem top="Текст вакансии">
          <Input
            value={vacancyText}
            onChange={(e) => setVacancyText(e.target.value)}
            placeholder="Разработка на Go..."
          />
        </FormItem>
        <FormItem>
          <Button size="l" stretched onClick={handleAnalyze} disabled={loading || !resumeId || !vacancyText.trim()}>
            {loading ? 'Анализ...' : 'Запустить анализ'}
          </Button>
        </FormItem>

        <ErrorMessage message={error} />

        {score !== null && (
          <p style={{ padding: '16px', fontWeight: 'bold', fontSize: '18px' }}>
            Результат: {score} / 100
          </p>
        )}
      </Group>
    </Panel>
  );
}
