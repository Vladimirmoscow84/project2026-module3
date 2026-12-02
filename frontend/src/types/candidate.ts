//types for candidate (user) and analisys
//it is a contract between front and backend

//User  - candidate
export interface Candidate{
    id: number;
    email: string;
}

//Response servers after valid entering
export interface LoginResponse{
    status: string;
}

//resume  - uploaded file
export interface Resume{
    resume_id: number;
    status: 'accepted' | 'parsed';
    text?: string;
}

//AnalisysResult
export interface AnalysisResult{
    score: number;
}

//Analysis (task)
export interface Analysis{
      analysis_id: number;
  status: 'queued' | 'running' | 'done' | 'error';
  result?: AnalysisResult;
}

//ApiError
export interface ApiError{
    error: {
    code: string;
    message: string;
  };
}