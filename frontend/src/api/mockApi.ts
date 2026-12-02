// mockApi - imitation responses api


import { LoginResponse, Resume, Analysis, ApiError } from '../types/candidate';

// delay imitation
const delay = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

// simple db in memory
let nextResumeId = 1;
let nextAnalysisId = 1;

// entrance (POST /login)
export async function login(email: string, password: string): Promise<LoginResponse> {
  await delay(500); // delay imitation

  if (email === 'learner-a@example.invalid' && password === 'passwordA123456') {
    return { status: 'ok' };
  }
  throw { error: { code: 'invalid_login', message: 'Invalid login' } } as ApiError;
}

// upload resumes ( POST /resumes).
export async function uploadResume(file: File): Promise<Resume> {
  await delay(500);

  if (file.size === 0) {
    throw { error: { code: 'empty_file', message: 'File does not contain text' } } as ApiError;
  }
  if (file.size > 5 * 1024 * 1024) {
    throw { error: { code: 'payload_too_large', message: 'File is too large (max 5 MB)' } } as ApiError;
  }

  const text = await file.text();
  if (text.trim().length === 0) {
    throw { error: { code: 'empty_file', message: 'File does not contain text' } } as ApiError;
  }

  return { resume_id: nextResumeId++, status: 'parsed', text};
}

// start analyses (POST /analyses).
export async function createAnalysis(resumeId: number, vacancyText: string): Promise<Analysis> {
  await delay(1000); 

  if (!vacancyText.trim()) {
    throw { error: { code: 'invalid_request', message: 'vacancy_text is required' } } as ApiError;
  }

  return {
    analysis_id: nextAnalysisId++,
    status: 'done',
    result: { score: Math.floor(Math.random() * 101) },
  };
}